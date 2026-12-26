/**
 * A single audio clock and output for the island, including the Songbook. Only a
 * gesture may open it. Closing on mute discards even sounds already scheduled
 * (a roll of thunder, a bark or the next beat) before a later click can resume them.
 */
export class SoundDevice extends EventTarget {
  readonly #make: () => AudioContext;
  #ctx: AudioContext | undefined;
  #hidden = false;
  #idleAt = 0;
  #idle = false;
  #enabled: boolean;

  constructor(enabled: boolean, make: () => AudioContext = () => new AudioContext()) {
    super();
    this.#enabled = enabled;
    this.#make = make;
  }

  /** A standalone Songbook can be ready to play before a device has opened. */
  get on(): boolean {
    return this.#enabled && (!this.#ctx || this.#idle || this.#ctx.state === "running");
  }

  get enabled(): boolean { return this.#enabled; }

  set enabled(on: boolean) {
    this.#enabled = on;
    if (on || !this.#ctx) return;
    const ctx = this.#ctx;
    this.#ctx = undefined;
    this.#idle = false;
    ctx.onstatechange = null;
    if (ctx.state !== "closed") void ctx.close().catch(() => {});
  }

  /** Call from a click or key press, including a retry after a browser interruption. */
  wake(): void {
    if (!this.#enabled || this.#hidden) return;
    if (!this.#ctx || this.#ctx.state === "closed") {
      try {
        this.#ctx = this.#make();
      } catch {
        this.#enabled = false;
        return;
      }
      const ctx = this.#ctx;
      ctx.onstatechange = () => {
        if (this.#hidden && ctx.state === "running") this.#suspend(ctx);
        this.dispatchEvent(new Event("change"));
      };
      this.#idleAt = this.#ctx.currentTime + 3;
    }
    if (!this.#idle) this.#resume(this.#ctx);
  }

  visibility(hidden: boolean): void {
    this.#hidden = hidden;
    const ctx = this.#ctx;
    if (!ctx) return;
    if (hidden) this.#suspend(ctx);
    else if (!this.#idle) this.#resume(ctx);
  }

  #suspend(ctx: AudioContext): void {
    // The tab may have come back or a new sound started while suspend was pending.
    void ctx.suspend().then(() => {
      if (ctx === this.#ctx && !this.#hidden && !this.#idle) this.#resume(ctx);
    }, () => {});
  }

  #resume(ctx: AudioContext): void {
    // A blocked resume may stay pending until the next gesture. Allow that gesture to retry.
    if (ctx.state !== "running" && ctx.state !== "closed") void ctx.resume().catch(() => {});
  }

  /** Each source extends the same quiet period. An idle flute cannot stop the waves. */
  use(heard: boolean): AudioContext | undefined {
    const ctx = this.#ctx;
    if (!ctx || ctx.state === "closed") return;
    if (this.#hidden) return ctx;
    if (heard) {
      this.#idleAt = ctx.currentTime + 3;
      if (this.#idle) {
        this.#idle = false;
        this.#resume(ctx);
      }
    } else if (!this.#idle && ctx.state === "running" && ctx.currentTime > this.#idleAt) {
      this.#idle = true;
      this.#suspend(ctx);
    }
    return ctx;
  }
}
