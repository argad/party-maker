// Отражение internal/proto. Менять только вместе с ним.

export type Role = "screen" | "player" | "host";

export type Phase =
  | "setup"
  | "lobby"
  | "pick"
  | "questionShown"
  | "buzzOpen"
  | "checking"
  | "answering"
  | "judging"
  | "dispute"
  | "voting"
  | "reveal"
  | "roundOver"
  | "finalEliminate"
  | "finalBet"
  | "finalAnswer"
  | "finalJudge"
  | "gameOver";

export interface Settings {
  readMs: number;
  /** Без заданного времени кнопка открывается в конце трека. */
  musicReadMs?: number;
  buzzMs: number;
  answerMs: number;
  /** Сколько есть у отвечавшего, чтобы решиться оспорить вердикт. */
  appealMs: number;
  /** Сколько идёт голосование по апелляции. */
  voteMs: number;
  musicHalfCredit: boolean;
  hasHost: boolean;
  firstTurn: "host" | "random";
  calibration: boolean;
}

export const defaultSettings = (): Settings => ({
  readMs: 5000,
  buzzMs: 10000,
  answerMs: 30000,
  appealMs: 10000,
  voteMs: 10000,
  musicHalfCredit: false,
  hasHost: false,
  firstTurn: "random",
  calibration: false,
});

export interface PackInfo {
  hasFinal: boolean;
  name: string;
  rounds: number;
  questions: number;
  warnings?: string[];
}

export interface PlayerView {
  id: string;
  name: string;
  score: number;
  connected: boolean;
}

export interface CellView {
  price: number;
  taken: boolean;
}

export interface ThemeView {
  name: string;
  questions: CellView[];
}

export interface RoundView {
  index: number;
  name: string;
  themes: ThemeView[];
}

/** Медиа приходит только экрану: у телефонов src всегда пуст. */
export interface AtomView {
  kind: "text" | "image" | "video" | "audio";
  text?: string;
  src?: string;
}

/** Итог автоматической сверки введённого ответа с паком. */
export type Verdict = "" | "half" | "correct" | "wrong";

export interface VoteView {
  /** Сколько согласилось с апелляцией. */
  for: number;
  against: number;
  pending?: string[];
  /** Сколько голосов «за» нужно, чтобы апелляция прошла. */
  needed: number;
}

export interface CurrentView {
  speech?: string;
  themeName: string;
  price: number;
  special?: string;
  scenario?: AtomView[];
  reveal?: AtomView[];
  playbackId?: number;
  answers?: string[];
  answererId?: string;
  answerText?: string;
  verdict?: Verdict;
  /** Отвечающий оспорил вердикт, идёт голосование. */
  aiUnavailable?: boolean;
  disputed?: boolean;
  appealEligible?: string[];
  passed?: string[];
  wrong?: string[];
  vote?: VoteView;
}

export interface FinalView {
  name: string;
  themes: { name: string; removed: boolean }[];
  players: {
    id: string;
    betPlaced: boolean;
    answered: boolean;
    bet?: number;
    answer?: string;
    verdict?: Verdict;
  }[];
}

export interface Narration {
  voice: string;
  speed: number;
  total: number;
  ready: number;
  failed: number;
  preview?: string;
}

export interface State {
  narration?: Narration;
  final?: FinalView;
  room: string;
  phase: Phase;
  paused: boolean;
  settings: Settings;
  pack?: PackInfo;
  players: PlayerView[];
  host?: PlayerView;
  screenOnline: boolean;
  turnPlayerId?: string;
  round?: RoundView;
  current?: CurrentView;
  /** Имя следующего раунда — только на заставке между раундами. */
  nextRoundName?: string;
  /** Остаток фазы на момент отправки; клиент отсчитывает сам. */
  remainingMs?: number;
  winnerIds?: string[];
}

export interface Welcome {
  playerId: string;
  role: Role;
  token: string;
  room: string;
}

export interface GameEvent {
  kind:
    | "buzzWon"
    | "scoreChanged"
    | "voteResult"
    | "gameOver"
    | "roomClosed";
  playerId?: string;
  delta?: number;
  score?: number;
  accept?: boolean;
  for?: number;
  against?: number;
  winnerIds?: string[];
  reason?: string;
}

export interface ServerError {
  code: string;
  message: string;
}

export interface ServerMsg {
  t: "welcome" | "state" | "event" | "error";
  welcome?: Welcome;
  state?: State;
  event?: GameEvent;
  error?: ServerError;
}

export interface Command {
  voice?: string;
  speed?: number;
  failed?: boolean;
  t: string;
  token?: string;
  name?: string;
  role?: Role;
  settings?: Settings;
  themeIdx?: number;
  questionIdx?: number;
  playbackId?: number;
  clientTs?: number;
  text?: string;
  accept?: boolean;
  playerId?: string;
  value?: number;
}
