/**
 * Разблокировка звука на экране.
 *
 * Браузер не даст воспроизвести звук, пока на вкладке не было
 * пользовательского жеста. У экрана жест есть всегда — «создать комнату»
 * и «начать игру», — и разблокировать надо именно на нём, один раз за жизнь
 * вкладки. Если тянуть до первого звукового вопроса, он молча не проиграется,
 * и это будет выглядеть как баг посреди партии.
 */
let primed = false;

export function primeAudio(): void {
  if (primed) return;
  primed = true;

  try {
    const Ctx = window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctx) return;

    const ctx = new Ctx();
    void ctx.resume();

    // Беззвучный щелчок: контексту нужно хоть что-то проиграть, чтобы
    // перейти в running.
    const source = ctx.createBufferSource();
    source.buffer = ctx.createBuffer(1, 1, ctx.sampleRate);
    source.connect(ctx.destination);
    source.start(0);
  } catch {
    // Нет Web Audio — не беда: жеста на вкладке всё равно достаточно
    // для <video> и <audio> в десктопных браузерах.
  }
}
