package proto

// Event — транзиентное событие.
//
// Снапшот описывает, «как есть», а анимации нужен факт перехода: кто именно
// выиграл кнопку и на сколько дрогнул баланс. Из двух соседних снапшотов это
// пришлось бы вычислять на клиенте, причём после реконнекта — неверно.
type Event struct {
	Kind string `json:"kind"`

	PlayerID string `json:"playerId,omitempty"`
	// Delta и Score — для scoreChanged.
	Delta int `json:"delta,omitempty"`
	Score int `json:"score,omitempty"`

	// Accept, For, Against — для voteResult.
	Accept  bool `json:"accept,omitempty"`
	For     int  `json:"for,omitempty"`
	Against int  `json:"against,omitempty"`

	// WinnerIDs — для gameOver.
	WinnerIDs []string `json:"winnerIds,omitempty"`

	// Reason — для roomClosed.
	Reason string `json:"reason,omitempty"`
}

// Виды событий.
const (
	EventBuzzWon      = "buzzWon"
	EventScoreChanged = "scoreChanged"
	EventVoteResult   = "voteResult"
	EventGameOver     = "gameOver"
	EventRoomClosed   = "roomClosed"
)

// Причины закрытия комнаты.
const (
	ReasonScreenGone = "screenGone"
	ReasonShutdown   = "shutdown"
)
