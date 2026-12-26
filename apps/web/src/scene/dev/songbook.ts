import type { ClockRules, WorldEvent } from "@symbios/contracts";
import { DRUM, soundsOf, tuneMillis } from "../tune.ts";
import { plain } from "./away.ts";
import type { Flute, Heard } from "./flute.ts";
import { islandTime } from "./mind-panel.ts";
import { MAX_FILE_BYTES, PAGE_SIZE, performances, readScore, Replay, type Score, songLink } from "./scores.ts";
import { el, picture } from "./ui.ts";

type Clock = Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay" | "stepMillis">;
const title = (s: Score) => plain(s.action.tune.title, 80) || "Untitled";
const instrument = (s: Score) => s.action.itemType === DRUM ? "Drum" : "Flute";
const seconds = (ms: number) => `${(ms / 1000).toFixed(1)}s`;

function button(label: string, click: () => void) {
  const b = el("button", "", label);
  b.onclick = click;
  return b;
}

/** Horizontal space is time, including rests. The pitch range fits the piece, even if it has just one pitch. */
function draw(score: Score) {
  const notes = el("div", "notes"), tune = score.action.tune, total = tuneMillis(tune);
  const sounds = soundsOf(tune), pitches = sounds.map(s => s.pitch);
  const highest = Math.max(...pitches), lowest = Math.min(...pitches);
  notes.setAttribute("aria-hidden", "true");
  for (const s of sounds) {
    const mark = el("i");
    mark.style.left = `${100 * s.from / total}%`;
    mark.style.width = `${100 * (s.until - s.from) / total}%`;
    mark.style.top = `${highest === lowest ? 50 : 12 + 76 * (highest - s.pitch) / (highest - lowest)}%`;
    notes.append(mark);
  }
  return notes;
}

/** Read-only, even for the creature's own score files. The live player has only one listener at a time. */
export class Songbook {
  readonly #source: string | readonly Score[];
  #file = false;
  readonly #clock: Clock;
  readonly #flute: Flute;
  readonly #dialog = el("dialog", "card songbook");
  readonly #list = el("div", "tunes");
  readonly #notice = el("p", "soft");
  readonly #refresh = button("Refresh", () => void this.#load());
  readonly #more = button("Earlier tunes", () => void this.#load(this.#before));
  readonly #blank = el("div", "paper");
  readonly #player = el("section", "player");
  readonly #muted = el("p", "soft", "Turn sound on to listen.");
  readonly #heading = el("h2", "own");
  readonly #label = el("p");
  readonly #line = el("div", "roll");
  readonly #seek = el("input");
  readonly #time = el("time");
  readonly #sound = el("button");
  readonly #play = button("Play", () => this.#toggle());
  readonly #copy = button("Copy link", () => void this.#share());
  readonly #feedback = el("p", "soft");
  readonly #link = el("input");
  #request: AbortController | undefined;
  #before: string | undefined;
  #replay: Replay | undefined;
  #selection = 0;
  #new = 0;

  constructor(parent: HTMLElement, source: string | readonly Score[], clock: Clock, flute: Flute, toggleSound: () => void) {
    this.#source = source;
    this.#clock = clock;
    this.#flute = flute;
    const root = el("div", "hud"), header = el("header"), name = el("h1", "", "Songbook");
    name.id = "songbook-title";
    name.insertAdjacentHTML("afterbegin", picture("song"));
    this.#dialog.setAttribute("aria-labelledby", name.id);
    this.#dialog.setAttribute("closedby", "any");
    const file = el("input");
    file.type = "file";
    file.accept = ".json,application/json";
    file.hidden = true;
    file.onchange = () => {
      const score = file.files?.[0];
      if (score) void this.#read(score);
      file.value = "";
    };
    const close = button("", () => this.#dialog.close());
    close.setAttribute("aria-label", "Close songbook");
    close.innerHTML = picture("close");
    const open = button("Open file", () => file.click());
    open.title = "Open a saved score on this device. It stays here.";
    header.append(name, file, open, close);

    const spread = el("div", "spread"), paper = el("div", "paper"), controls = el("div", "controls"), share = el("div", "controls");
    this.#seek.type = "range";
    this.#seek.step = "1";
    this.#seek.setAttribute("aria-label", "Seek through tune");
    this.#seek.onkeydown = e => {
      if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
      e.preventDefault();
      const step = e.shiftKey ? 1000 : 100;
      this.#seek.valueAsNumber += e.key === "ArrowRight" ? step : -step;
      this.#seek.dispatchEvent(new Event("input"));
    };
    this.#seek.oninput = () => {
      this.#replay?.seek(this.#seek.valueAsNumber, performance.now());
      this.#update();
    };
    this.#play.className = "play";
    flute.device.addEventListener("change", () => this.#soundChanged());
    this.#sound.onclick = () => {
      toggleSound();
      this.#soundChanged();
    };
    controls.append(this.#play, button("Stop", () => {
      this.#pause();
      this.#replay?.seek(0, performance.now());
      this.#update();
    }), this.#time, this.#sound);
    this.#link.readOnly = this.#link.hidden = true;
    this.#link.setAttribute("aria-label", "Link to this performance");
    share.append(button("Save score", () => this.#save()), this.#copy);
    paper.append(this.#label, this.#heading, this.#line);
    this.#blank.append(el("h2", "own", "Flute & drum"), el("p", "", "Choose a performance or open a saved score from this device."));
    this.#player.append(paper, controls, this.#muted, share, this.#link);

    const archive = el("section"), top = el("header");
    const live = typeof source === "string";
    this.#refresh.hidden = !live;
    top.append(el("h2", "", live ? "On the island" : "In this collection"), this.#refresh);
    this.#notice.setAttribute("role", "status");
    this.#feedback.setAttribute("role", "status");
    archive.append(top, this.#notice, this.#list, this.#more);
    const left = el("div");
    left.append(this.#blank, this.#player, this.#feedback);
    spread.append(left, archive);
    this.#dialog.append(header, spread);
    root.append(this.#dialog);
    parent.append(root);
    this.#dialog.onclose = () => {
      this.#request?.abort();
      this.#clear();
    };
    document.addEventListener("visibilitychange", () => { if (this.open && document.hidden) this.#pause(); });
  }

  get open(): boolean { return this.#dialog.open; }
  get fresh(): number { return this.#new; }

  show(id?: string): void {
    this.#clear();
    if (!this.open) this.#dialog.showModal();
    void this.#load(undefined, id);
  }

  #soundChanged(): void {
    if (!this.open) return;
    if (!this.#flute.on) this.#pause();
    else this.#update();
  }

  hear({ payload }: WorldEvent): void {
    if (payload.type !== "action_status_changed" || payload.kind !== "play" || payload.status !== "completed") return;
    this.#new++;
    this.#refresh.textContent = "New tunes";
  }

  frame(now: number): Heard | undefined {
    if (!this.#replay?.playing) return undefined;
    const heard = this.#replay.frame(now);
    this.#position();
    if (!heard) this.#update();
    return heard;
  }

  #clear(): void {
    this.#selection++;
    this.#pause();
    this.#replay = undefined;
    this.#list.replaceChildren();
    this.#blank.hidden = false;
    this.#more.hidden = this.#player.hidden = this.#link.hidden = true;
    this.#feedback.textContent = "";
  }

  /** A refresh never interrupts the piece being heard, including a file opened while a request was outstanding. */
  async #load(before?: string, id?: string): Promise<void> {
    this.#request?.abort();
    const { signal } = this.#request = new AbortController(), selection = this.#selection;
    const fresh = this.#new;
    this.#refresh.disabled = this.#more.disabled = true;
    this.#notice.textContent = "Looking for tunes…";
    try {
      const scores = typeof this.#source === "string"
        ? await performances(this.#source, before ? { before } : {}, signal)
        : this.#source;
      if (signal.aborted) return;
      if (!before) {
        this.#list.replaceChildren();
        this.#list.scrollTop = 0;
        this.#new -= fresh;
        if (!this.#new) this.#refresh.textContent = "Refresh";
      }
      const previous = this.#list.childElementCount;
      for (const score of scores) {
        const b = button("", () => this.#choose(score, false));
        b.dataset.id = score.commandId;
        b.append(el("span", "own", title(score)), el("small", "", `${instrument(score)} · ${islandTime(score.observedTick, this.#clock)} · ${seconds(tuneMillis(score.action.tune))}`));
        this.#list.append(b);
      }
      if (before) (this.#list.children[previous] as HTMLElement | undefined)?.focus();
      this.#before = scores.at(-1)?.commandId;
      this.#more.hidden = typeof this.#source !== "string" || scores.length < PAGE_SIZE;
      this.#notice.textContent = this.#list.childElementCount ? "" : "No tunes yet. Finished performances will appear here.";
      this.#highlight();
      if (selection !== this.#selection || this.#replay) return;
      if (id === undefined) {
        if (scores[0]) this.#choose(scores[0], false);
        return;
      }
      const linked = scores.find(s => s.commandId === id) ??
        (typeof this.#source === "string" ? (await performances(this.#source, { commandId: id }, signal))[0] : undefined);
      if (linked && !signal.aborted && selection === this.#selection) this.#choose(linked, false);
    } catch {
      if (!signal.aborted) this.#notice.textContent = id !== undefined ? "Couldn’t open that performance. Try another tune or refresh." : "Couldn’t load tunes. Try again or open a saved file.";
    } finally {
      if (!signal.aborted) this.#refresh.disabled = this.#more.disabled = false;
    }
  }

  #highlight(): void {
    for (const row of this.#list.children) row.setAttribute("aria-current", String(!this.#file && (row as HTMLElement).dataset.id === this.#replay?.score.commandId));
  }

  #choose(score: Score, local: boolean): void {
    this.#selection++;
    this.#pause();
    this.#replay = new Replay(score);
    this.#blank.hidden = true;
    this.#player.hidden = false;
    this.#feedback.textContent = "";
    this.#file = local;
    this.#copy.hidden = local || typeof this.#source !== "string";
    this.#link.hidden = true;
    this.#heading.textContent = title(score);
    this.#label.textContent = `${instrument(score)} · ${local ? "From this device" : islandTime(score.observedTick, this.#clock)}`;
    this.#seek.max = String(this.#replay.duration);
    this.#line.replaceChildren(draw(score), this.#seek);
    this.#highlight();
    this.#update();
  }

  #toggle(): void {
    if (!this.#flute.on || this.#replay?.playing) return this.#pause();
    this.#flute.wake();
    this.#replay?.play(performance.now());
    this.#update();
  }

  #pause(): void {
    this.#replay?.pause();
    this.#flute.frame(undefined);
    this.#update();
  }

  #update(): void {
    this.#play.textContent = this.#replay?.playing ? "Pause" : "Play";
    this.#play.disabled = !this.#flute.on;
    this.#muted.hidden = this.#flute.on;
    this.#sound.innerHTML = picture(this.#flute.on ? "sound" : "silence");
    this.#sound.setAttribute("aria-pressed", String(this.#flute.on));
    this.#sound.setAttribute("aria-label", "Sound");
    this.#sound.title = this.#flute.on ? "Turn sound off" : "Turn sound on to listen";
    this.#position();
  }

  #position(): void {
    if (!this.#replay) return;
    const { at, duration } = this.#replay;
    this.#line.style.setProperty("--at", `${100 * at / duration}%`);
    this.#seek.value = String(Math.round(at));
    const text = `${seconds(at)} / ${seconds(duration)}`;
    if (this.#time.textContent !== text) {
      this.#time.textContent = text;
      this.#seek.setAttribute("aria-valuetext", text);
    }
  }

  async #read(file: File): Promise<void> {
    const selection = ++this.#selection;
    try {
      if (file.size > MAX_FILE_BYTES) throw new Error("Too large");
      const score = readScore(await file.text());
      if (selection === this.#selection) this.#choose(score, true);
    } catch {
      if (selection === this.#selection) this.#feedback.textContent = "Couldn’t open that file. Choose a saved flute or drum score (.json).";
    }
  }

  #save(): void {
    if (!this.#replay) return;
    const a = el("a"), { score } = this.#replay;
    a.href = URL.createObjectURL(new Blob([JSON.stringify(score) + "\n"], { type: "application/json" }));
    a.download = `${score.commandId}.json`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    this.#feedback.textContent = "Use Open file to hear the saved score again.";
  }

  async #share(): Promise<void> {
    const replay = this.#replay;
    if (!replay || this.#copy.hidden) return;
    const url = songLink(location.href, replay.score.commandId);
    try {
      await navigator.clipboard.writeText(url);
      if (this.#replay === replay) this.#feedback.textContent = "Link copied. Anyone with access to the island can open it.";
    } catch {
      if (this.#replay !== replay) return;
      this.#feedback.textContent = "Copy this link to share the performance.";
      this.#link.hidden = false;
      this.#link.value = url;
      this.#link.select();
    }
  }
}
