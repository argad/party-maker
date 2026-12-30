// Package proto описывает протокол WebSocket между сервером и тремя клиентами:
// экраном на телевизоре, телефоном игрока и телефоном ведущего.
//
// Сервер шлёт снапшот состояния целиком на каждое изменение, а не диффы:
// состояние — единицы килобайт, зато реконнект ничем не отличается от
// обычного обновления. Отдельно идут события (Event) — они нужны анимации,
// которой мало знать «как есть», нужен факт перехода.
package proto

// Role — роль клиента в комнате.
type Role string

const (
	RoleScreen Role = "screen"
	RolePlayer Role = "player"
	RoleHost   Role = "host"
)

func (r Role) Valid() bool {
	return r == RoleScreen || r == RolePlayer || r == RoleHost
}

// Phase — фаза комнаты. Пауза фазой не является: это отдельный флаг,
// комната замирает в текущей фазе.
type Phase string

const (
	PhaseSetup          Phase = "setup"         // экран настраивает игру и грузит пак
	PhaseLobby          Phase = "lobby"         // показан QR, игроки заходят
	PhasePick           Phase = "pick"          // ходящий выбирает вопрос
	PhaseQuestionShown  Phase = "questionShown" // вопрос на экране, кнопка ещё закрыта
	PhaseBuzzOpen       Phase = "buzzOpen"      // можно жать кнопку
	PhaseChecking       Phase = "checking"
	PhaseAnswering      Phase = "answering" // выигравший кнопку отвечает
	PhaseJudging        Phase = "judging"   // ведущий судит
	PhaseDispute        Phase = "dispute"   // ответ не совпал, отвечающий может оспорить
	PhaseVoting         Phase = "voting"    // игроки решают судьбу апелляции
	PhaseReveal         Phase = "reveal"    // показан правильный ответ
	PhaseRoundOver      Phase = "roundOver" // раунд кончился
	PhaseFinalEliminate Phase = "finalEliminate"
	PhaseFinalBet       Phase = "finalBet"
	PhaseFinalAnswer    Phase = "finalAnswer"
	PhaseFinalJudge     Phase = "finalJudge"
	PhaseGameOver       Phase = "gameOver" // игра кончилась
)

// MaxPlayers — предел из docs/product.md. Ведущий и экран в него не входят.
const MaxPlayers = 10

// Типы команд клиент → сервер.
const (
	CmdJoin       = "join"
	CmdSettings   = "settings"
	CmdNarration  = "narration"
	CmdStart      = "start"
	CmdPick       = "pick"
	CmdEliminate  = "eliminate"
	CmdBet        = "bet"
	CmdSkip       = "skip"
	CmdMediaDone  = "mediaDone"
	CmdPass       = "pass"
	CmdBuzz       = "buzz"
	CmdAnswer     = "answer"
	CmdDispute    = "dispute"
	CmdVote       = "vote"
	CmdJudge      = "judge"
	CmdSetBalance = "setBalance"
	CmdSetTurn    = "setTurn"
)

// Command — сообщение клиент → сервер.
//
// Структура плоская: команд немного, поля не пересекаются по смыслу,
// а разбор в два прохода (конверт, потом полезная нагрузка) на таком объёме
// только добавил бы кода.
type Command struct {
	T string `json:"t"`

	// join
	Token string `json:"token,omitempty"`
	Name  string `json:"name,omitempty"`
	Role  Role   `json:"role,omitempty"`

	// settings
	Settings *Settings `json:"settings,omitempty"`
	Voice    string    `json:"voice,omitempty"`
	Speed    int       `json:"speed,omitempty"` // скорость воспроизведения в процентах

	// pick, eliminate (только ThemeIdx)
	ThemeIdx    int `json:"themeIdx,omitempty"`
	QuestionIdx int `json:"questionIdx,omitempty"`

	// mediaDone
	PlaybackID int  `json:"playbackId,omitempty"`
	Failed     bool `json:"failed,omitempty"`

	// buzz: клиентская метка времени. В MVP игнорируется — калибровки нет,
	// поле заведено сразу, чтобы включение калибровки не меняло протокол.
	ClientTS int64 `json:"clientTs,omitempty"`

	// answer
	Text string `json:"text,omitempty"`

	// vote (согласен с апелляцией), judge
	Accept bool `json:"accept,omitempty"`

	// setBalance, setTurn, judge в финале (PlayerID), bet (Value)
	PlayerID string `json:"playerId,omitempty"`
	Value    int    `json:"value,omitempty"`
}

// Типы сообщений сервер → клиент.
const (
	MsgWelcome = "welcome"
	MsgState   = "state"
	MsgEvent   = "event"
	MsgError   = "error"
)

// ServerMsg — сообщение сервер → клиент.
type ServerMsg struct {
	T string `json:"t"`

	Welcome *Welcome `json:"welcome,omitempty"`
	State   *State   `json:"state,omitempty"`
	Event   *Event   `json:"event,omitempty"`
	Error   *Error   `json:"error,omitempty"`
}

// Welcome отправляется одному клиенту сразу после join.
//
// Токен не включается в рассылку State.
type Welcome struct {
	PlayerID string `json:"playerId"`
	Role     Role   `json:"role"`
	// Token клиент кладёт в localStorage и присылает при реконнекте.
	Token string `json:"token"`
	Room  string `json:"room"`
}

// Error — отказ на команду.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Коды ошибок.
const (
	ErrBadRequest  = "badRequest"
	ErrWrongPhase  = "wrongPhase"
	ErrForbidden   = "forbidden"
	ErrNotYourTurn = "notYourTurn"
	ErrRoomFull    = "roomFull"
	ErrRoomClosed  = "roomClosed"
	ErrTaken       = "taken"
	// ErrReplaced — на это место зашли из другого соединения. Клиент,
	// получивший такую ошибку, переподключаться не должен: иначе две вкладки
	// одного браузера будут бесконечно выбивать друг друга.
	ErrReplaced = "replaced"
)

// Settings — настройки игры. Задаются экраном до показа QR и на всю игру
// фиксируются.
type Settings struct {
	// ReadMS — сколько вопрос висит до открытия кнопки (ведущий читает вслух).
	ReadMS int `json:"readMs"`
	// MusicReadMS задаёт задержку для вопросов с аудио. nil — до конца трека.
	MusicReadMS *int `json:"musicReadMs,omitempty"`
	// BuzzMS — сколько кнопка остаётся открытой.
	BuzzMS int `json:"buzzMs"`
	// AnswerMS — сколько даётся на ответ выигравшему кнопку.
	AnswerMS int `json:"answerMs"`
	// AppealMS — сколько есть у отвечавшего, чтобы решиться оспорить вердикт.
	AppealMS int `json:"appealMs"`
	// VoteMS — сколько идёт голосование по апелляции.
	VoteMS int `json:"voteMs"`

	MusicHalfCredit bool `json:"musicHalfCredit"`
	HasHost         bool `json:"hasHost"`
	// FirstTurn: "host" — первый ход назначает ведущий, "random" — жребий.
	FirstTurn string `json:"firstTurn"`

	// Calibration зарезервирован под синхронизацию часов клиентов.
	// В MVP всегда false и в интерфейсе скрыт.
	Calibration bool `json:"calibration"`
}

const (
	FirstTurnHost   = "host"
	FirstTurnRandom = "random"
)

// DefaultSettings — с чем открывается страница создания комнаты.
func DefaultSettings() Settings {
	return Settings{
		ReadMS:      5000,
		BuzzMS:      10000,
		AnswerMS:    30000,
		AppealMS:    10000,
		VoteMS:      10000,
		HasHost:     false,
		FirstTurn:   FirstTurnRandom,
		Calibration: false,
	}
}

// Normalize приводит настройки к допустимым границам. Значения приходят
// из браузера, доверять им нельзя: нулевой таймер запер бы игру навсегда.
func (s Settings) Normalize() Settings {
	s.ReadMS = clamp(s.ReadMS, 0, 120_000)
	if s.MusicReadMS != nil {
		ms := clamp(*s.MusicReadMS, 0, 120_000)
		s.MusicReadMS = &ms
	}
	s.BuzzMS = clamp(s.BuzzMS, 1000, 120_000)
	s.AnswerMS = clamp(s.AnswerMS, 1000, 300_000)
	s.AppealMS = clamp(s.AppealMS, 1000, 120_000)
	s.VoteMS = clamp(s.VoteMS, 1000, 120_000)

	if s.FirstTurn != FirstTurnHost {
		s.FirstTurn = FirstTurnRandom
	}
	// Ведущего нет — назначать первый ход некому.
	if !s.HasHost {
		s.FirstTurn = FirstTurnRandom
	}
	// Калибровки в MVP нет, что бы ни прислал клиент.
	s.Calibration = false
	return s
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
