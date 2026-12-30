package proto

// State — снапшот комнаты.
//
// Комната собирает полный снапшот, а перед отправкой прогоняет его через
// Project: игрок не должен получить правильный ответ, а телефоны — ссылки
// на медиа. Фильтрация именно здесь, на сервере. Прятать это на клиенте
// бессмысленно — devtools открываются в два клика.
//
// Содержимое ещё не открытого вопроса в снапшот не попадает вообще:
// в сетке лежат только стоимость и признак «сыграно», а текст и медиа
// появляются в Current, когда вопрос открыт.
type State struct {
	Room   string `json:"room"`
	Phase  Phase  `json:"phase"`
	Paused bool   `json:"paused"`

	Settings  Settings   `json:"settings"`
	Narration *Narration `json:"narration,omitempty"`
	Pack      *PackInfo  `json:"pack,omitempty"`

	Players []PlayerView `json:"players"`
	Host    *PlayerView  `json:"host,omitempty"`
	// ScreenOnline false означает, что комната на паузе и ждёт возврата экрана.
	ScreenOnline bool `json:"screenOnline"`

	// TurnPlayerID — чей ход выбирать вопрос. Пусто, если ход ещё не назначен
	// (например, все игроки отвалились).
	TurnPlayerID string `json:"turnPlayerId,omitempty"`

	Round   *RoundView   `json:"round,omitempty"`
	Current *CurrentView `json:"current,omitempty"`
	Final   *FinalView   `json:"final,omitempty"`
	// NextRoundName заполняется в roundOver: на заставке между раундами
	// экран показывает, что будет дальше, а Round всё ещё описывает
	// доигранный раунд.
	NextRoundName string `json:"nextRoundName,omitempty"`

	// RemainingMS — сколько осталось до конца текущей фазы. Считается в момент
	// отправки, поэтому не зависит от того, насколько верно идут часы клиента.
	// Клиент рисует отсчёт сам, тики по сети не гоняются.
	RemainingMS int `json:"remainingMs,omitempty"`

	// WinnerIDs заполняется в gameOver. Победителей может быть несколько.
	WinnerIDs []string `json:"winnerIds,omitempty"`
}

// Narration доступна только экрану, если сервер запущен с локальным синтезом.
type Narration struct {
	Voice   string `json:"voice"`
	Speed   int    `json:"speed"`
	Total   int    `json:"total"`
	Ready   int    `json:"ready"`
	Failed  int    `json:"failed"`
	Preview string `json:"preview,omitempty"`
}

type PackInfo struct {
	HasFinal  bool   `json:"hasFinal"`
	Name      string `json:"name"`
	Rounds    int    `json:"rounds"`
	Questions int    `json:"questions"`
	// Warnings показываются только экрану: это отчёт об импорте.
	Warnings []string `json:"warnings,omitempty"`
}

type FinalView struct {
	Name    string        `json:"name"`
	Themes  []FinalTheme  `json:"themes"`
	Players []FinalPlayer `json:"players"`
}

type FinalTheme struct {
	Name    string `json:"name"`
	Removed bool   `json:"removed"`
}

type FinalPlayer struct {
	ID        string  `json:"id"`
	BetPlaced bool    `json:"betPlaced"`
	Answered  bool    `json:"answered"`
	Bet       int     `json:"bet,omitempty"`
	Answer    string  `json:"answer,omitempty"`
	Verdict   Verdict `json:"verdict,omitempty"`
}

type PlayerView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Score     int    `json:"score"`
	Connected bool   `json:"connected"`
}

type RoundView struct {
	Index  int         `json:"index"`
	Name   string      `json:"name"`
	Themes []ThemeView `json:"themes"`
}

type ThemeView struct {
	Name      string     `json:"name"`
	Questions []CellView `json:"questions"`
}

// CellView — клетка сетки. Ничего, кроме цены и признака «сыграно»:
// содержимое вопроса до его открытия не покидает сервер.
type CellView struct {
	Price int  `json:"price"`
	Taken bool `json:"taken"`
}

// CurrentView — открытый вопрос.
type CurrentView struct {
	ThemeName string `json:"themeName"`
	Price     int    `json:"price"`
	// Special — auction или bagcat. В MVP на ход игры не влияет, но экран
	// может это показать.
	Special string `json:"special,omitempty"`

	Scenario []AtomView `json:"scenario,omitempty"`
	Reveal   []AtomView `json:"reveal,omitempty"`
	Answers  []string   `json:"answers,omitempty"`
	// PlaybackID есть только у экрана, пока сервер ждёт окончания воспроизведения.
	PlaybackID int    `json:"playbackId,omitempty"`
	Speech     string `json:"speech,omitempty"`

	// AnswererID — кто выиграл кнопку и отвечает.
	AnswererID string `json:"answererId,omitempty"`
	// AnswerText — что он ввёл (режим без ведущего).
	AnswerText string `json:"answerText,omitempty"`
	// Verdict — итог автоматической сверки введённого ответа с паком.
	Verdict Verdict `json:"verdict,omitempty"`
	// Disputed — отвечающий оспорил вердикт, идёт голосование.
	AIUnavailable bool `json:"aiUnavailable,omitempty"`
	Disputed      bool `json:"disputed,omitempty"`
	// Wrong — кто уже ответил неверно на этот вопрос: они кнопку не жмут.
	AppealEligible []string `json:"appealEligible,omitempty"`
	Passed         []string `json:"passed,omitempty"`
	Wrong          []string `json:"wrong,omitempty"`

	Vote *VoteView `json:"vote,omitempty"`
}

// Verdict — результат сверки введённого ответа с правильным.
type Verdict string

const (
	VerdictNone    Verdict = ""
	VerdictHalf    Verdict = "half"
	VerdictCorrect Verdict = "correct"
	VerdictWrong   Verdict = "wrong"
)

type VoteView struct {
	// For — сколько согласилось с апелляцией.
	For     int `json:"for"`
	Against int `json:"against"`
	// Pending — кто ещё не проголосовал. Отвечающего среди них нет:
	// свою апелляцию он не судит.
	Pending []string `json:"pending,omitempty"`
	// Needed — сколько голосов «за» нужно, чтобы апелляция прошла.
	Needed int `json:"needed"`
}

type AtomView struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
	// Src — ссылка на медиа. Заполняется только для экрана.
	Src string `json:"src,omitempty"`
}

// Project возвращает снапшот в проекции на роль.
//
// Экран получает всё: он и есть телевизор. Ведущий — текст вопроса и
// правильный ответ, без медиа: показывать видео на его телефоне незачем,
// он смотрит на общий экран. Игрок — только текст вопроса, а правильный
// ответ лишь после раскрытия.
func (s State) Project(role Role) State {
	return s.ProjectFor(role, "")
}

// ProjectFor открывает ещё не объявленные ставки и ответы только их автору.
func (s State) ProjectFor(role Role, id string) State {
	if s.Final != nil {
		f := *s.Final
		f.Players = append([]FinalPlayer(nil), f.Players...)
		for i, p := range f.Players {
			if p.Verdict == VerdictNone && !(role == RolePlayer && p.ID == id) {
				f.Players[i].Bet = 0
				f.Players[i].Answer = ""
			}
		}
		s.Final = &f
	}
	if role != RoleScreen {
		s.Narration = nil
	}
	if role != RoleScreen && s.Pack != nil {
		pack := *s.Pack
		pack.Warnings = nil
		s.Pack = &pack
	}

	if s.Current != nil {
		cur := *s.Current
		if s.Final != nil && !s.answerVisible() && !(s.Phase == PhaseFinalJudge && role == RoleHost) {
			cur.AnswerText = ""
		}

		// Медиа уходит только на экран: телефоны его не показывают, а значит
		// и ссылки им не нужны.
		if role != RoleScreen {
			cur.Scenario = textOnly(cur.Scenario)
			cur.Reveal = textOnly(cur.Reveal)
			cur.PlaybackID = 0
			cur.Speech = ""
		}

		// Пока ответ не раскрыт, он не покидает сервер — кроме телефона
		// ведущего (тот по нему судит) и голосования по апелляции: не зная
		// правильного ответа, игроки не смогут решить, засчитывать ли спорный.
		//
		// Именно поэтому после апелляции вопрос закрывается, а не возвращается
		// остальным: ответ они уже увидели.
		if !s.answerVisible() {
			cur.Reveal = nil
			if role != RoleHost {
				cur.Answers = nil
			}
		}
		s.Current = &cur
	}

	return s
}

// answerVisible — можно ли показывать правильный ответ всем в этой фазе.
func (s State) answerVisible() bool {
	return s.Phase == PhaseDispute || s.Phase == PhaseReveal || s.Phase == PhaseGameOver || s.Phase == PhaseVoting
}

// textOnly оставляет только текстовые атомы: медиа на телефоны не уходит,
// вместе с ним не уходят и ссылки на него.
func textOnly(atoms []AtomView) []AtomView {
	if len(atoms) == 0 {
		return nil
	}
	out := make([]AtomView, 0, len(atoms))
	for _, a := range atoms {
		if a.Kind == "text" {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
