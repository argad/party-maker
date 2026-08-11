// Отражение internal/proto. Менять только вместе с ним.

export type Role = "screen" | "player" | "host";

export type Phase =
  | "setup"
  | "lobby"
  | "pick"
  | "questionShown"
  | "buzzOpen"
  | "answering"
  | "judging"
  | "voting"
  | "reveal"
  | "roundOver"
  | "gameOver";

export interface Settings {
  readMs: number;
  buzzMs: number;
  answerMs: number;
  voteMs: number;
  hasHost: boolean;
  firstTurn: "host" | "random";
  calibration: boolean;
}

export const defaultSettings = (): Settings => ({
  readMs: 5000,
  buzzMs: 10000,
  answerMs: 30000,
  voteMs: 10000,
  hasHost: false,
  firstTurn: "random",
  calibration: false,
});

export interface PackInfo {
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

export interface VoteView {
  for: number;
  against: number;
  pending?: string[];
}

export interface CurrentView {
  themeName: string;
  price: number;
  special?: string;
  scenario?: AtomView[];
  reveal?: AtomView[];
  answers?: string[];
  answererId?: string;
  answerText?: string;
  wrong?: string[];
  vote?: VoteView;
}

export interface State {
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
  t: string;
  token?: string;
  name?: string;
  role?: Role;
  settings?: Settings;
  themeIdx?: number;
  questionIdx?: number;
  clientTs?: number;
  text?: string;
  accept?: boolean;
  playerId?: string;
  value?: number;
}
