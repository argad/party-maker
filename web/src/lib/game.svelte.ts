import type { Command, GameEvent, Role, ServerError, ServerMsg, State, Welcome } from "./types";

/** Как часто пересчитывается локальный отсчёт таймера. */
const TICK_MS = 100;

const BACKOFF_MS = [500, 1000, 2000, 4000, 5000];

/**
 * Game — единственный источник правды на клиенте.
 *
 * Сервер шлёт снапшот целиком на каждое изменение, поэтому здесь ничего
 * не вычисляется и не накапливается: пришло состояние — заменили. Реконнект
 * по этой же причине ничем не отличается от обычного обновления.
 *
 * Таймер отсчитывается локально от присланного остатка: часы на телефоне
 * могут идти как угодно, и сравнивать их с серверными нельзя.
 */
export class Game {
  state = $state<State | null>(null);
  self = $state<Welcome | null>(null);
  error = $state<ServerError | null>(null);
  live = $state(false);
  /** Заполняется, когда возвращаться уже некуда: комнату закрыли или не пустили. */
  fatal = $state<string | null>(null);

  private now = $state(Date.now());
  private deadline = $state(0);
  /** Длительность текущей фазы — для полоски прогресса. */
  private total = $state(0);
  private phaseAtDeadline = "";

  /** Сколько осталось до конца фазы, мс. Ноль — таймера нет. */
  remainingMs = $derived(this.deadline === 0 ? 0 : Math.max(0, this.deadline - this.now));
  /** Доля прошедшего времени фазы, 0..1. */
  progress = $derived(this.total === 0 ? 0 : 1 - this.remainingMs / this.total);

  private ws: WebSocket | null = null;
  private timer: ReturnType<typeof setInterval> | null = null;
  private retry = 0;
  private stopped = false;
  private listeners: ((e: GameEvent) => void)[] = [];

  constructor(
    private room: string,
    private opts: { role: Role; name?: string; token?: string },
  ) {}

  /** onEvent подписывает на транзиентные события — они нужны анимациям. */
  onEvent(fn: (e: GameEvent) => void): () => void {
    this.listeners.push(fn);
    return () => {
      this.listeners = this.listeners.filter((l) => l !== fn);
    };
  }

  get storageKey(): string {
    return `pm:${this.opts.role}:${this.room}`;
  }

  private savedToken(): string | undefined {
    try {
      return localStorage.getItem(this.storageKey) ?? this.opts.token;
    } catch {
      return this.opts.token;
    }
  }

  start() {
    this.stopped = false;
    this.timer ??= setInterval(() => (this.now = Date.now()), TICK_MS);
    this.open();
  }

  stop() {
    this.stopped = true;
    if (this.timer) {
      clearInterval(this.timer);
      this.timer = null;
    }
    this.ws?.close();
    this.ws = null;
  }

  send(cmd: Command) {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(cmd));
    }
  }

  private open() {
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(`${proto}//${location.host}/ws?room=${encodeURIComponent(this.room)}`);
    this.ws = ws;

    ws.onopen = () => {
      this.live = true;
      this.retry = 0;
      this.send({
        t: "join",
        token: this.savedToken(),
        name: this.opts.name,
        role: this.opts.role,
      });
    };

    ws.onmessage = (ev) => this.receive(JSON.parse(ev.data as string) as ServerMsg);

    ws.onclose = () => {
      this.live = false;
      this.ws = null;
      if (this.stopped || this.fatal) return;

      // Телефон уснул, вкладка ушла в фон, сеть моргнула — возвращаемся
      // по токену на своё место.
      const wait = BACKOFF_MS[Math.min(this.retry++, BACKOFF_MS.length - 1)];
      setTimeout(() => {
        if (!this.stopped && !this.fatal) this.open();
      }, wait);
    };
  }

  private receive(msg: ServerMsg) {
    switch (msg.t) {
      case "welcome":
        this.self = msg.welcome ?? null;
        this.error = null;
        if (msg.welcome) {
          try {
            localStorage.setItem(this.storageKey, msg.welcome.token);
          } catch {
            // Приватный режим — обойдёмся без реконнекта по токену.
          }
        }
        break;

      case "state":
        if (msg.state) this.applyState(msg.state);
        break;

      case "event":
        if (msg.event) {
          if (msg.event.kind === "roomClosed") {
            this.fatal =
              msg.event.reason === "screenGone"
                ? "Комната закрыта: экран не вернулся"
                : "Сервер остановлен";
          }
          for (const fn of this.listeners) fn(msg.event);
        }
        break;

      case "error":
        this.error = msg.error ?? null;
        // Отказ до входа означает, что нас не пустили: молча ретраить нельзя,
        // иначе человек будет смотреть на бесконечное «подключение».
        if (!this.self && msg.error) this.fatal = msg.error.message;
        // Место занял кто-то другой. Переподключаться нельзя: мы выбьем его,
        // он выбьет нас, и так по кругу.
        if (msg.error?.code === "replaced") this.fatal = msg.error.message;
        break;
    }
  }

  private applyState(next: State) {
    this.state = next;

    const left = next.remainingMs ?? 0;
    if (left === 0) {
      this.deadline = 0;
      this.total = 0;
      this.phaseAtDeadline = "";
      return;
    }

    this.now = Date.now();
    this.deadline = this.now + left;
    // Длительность фазы берётся из первого снапшота этой фазы: следующие
    // приходят уже с меньшим остатком.
    if (this.phaseAtDeadline !== next.phase) {
      this.phaseAtDeadline = next.phase;
      this.total = left;
    } else if (left > this.total) {
      this.total = left;
    }
  }
}
