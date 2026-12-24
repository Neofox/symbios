import { validate, type ClockRules, type CommandId, type Letter, type LetterFrom, type NewLetter, type WorldEvent } from "@symbios/contracts";
import { ObserverHttpError } from "../../observer.ts";
import { islandTime } from "./mind-panel.ts";
import { el, picture, upper } from "./ui.ts";

/**
 * The letters between the creature and whoever watches it. The world keeps them. This page reads them
 * once, follows the stream's events from then on, and posts what is written here. A letter is somebody
 * else's text, so it goes to the page as text only.
 */

/** The contract's limits, in characters and not in UTF-16 units. */
export const MOST_WORDS = 600;
const MOST_NAME = 40;
/** The counter shows from this many characters before the end on. */
const NEAR_END = 80;
/** As many as a world keeps. */
const KEPT = 200;
/** Milliseconds until the page asks again for letters that did not come. */
const AGAIN = 5000;

export const lengthOf = (words: string): number => [...words].length;

// ---- what the page knows of the letter box

/** The letters after the world told all that it keeps. It can have told of one that is newer than its answer. */
export function received(known: readonly Letter[], page: readonly Letter[]): Letter[] {
  const newest = page.at(-1)?.id ?? 0;
  const read = new Map(known.map((l) => [l.id, l.readTick]));
  const told = page.map((l) => {
    const readTick = l.readTick ?? read.get(l.id);
    return readTick === undefined ? l : { ...l, readTick };
  });
  return [...told, ...known.filter((l) => l.id > newest)];
}

/** The letters after an event of the world. Hearing it twice changes nothing. */
export function heard(known: readonly Letter[], { tick, payload }: Pick<WorldEvent, "tick" | "payload">): readonly Letter[] {
  if (payload.type === "letter_posted") return withLetter(known, payload.letter);
  if (payload.type !== "letters_read") return known;
  const read = new Set(payload.letterIds);
  return known.some((l) => read.has(l.id) && l.readTick === undefined)
    ? known.map((l) => (read.has(l.id) && l.readTick === undefined ? { ...l, readTick: tick } : l))
    : known;
}

function withLetter(known: readonly Letter[], letter: Letter): readonly Letter[] {
  if (known.some((l) => l.id === letter.id)) return known;
  return [...known, letter].sort((a, b) => a.id - b.id).slice(-KEPT);
}

const waits = (l: Letter) => l.from === "visitor" && l.readTick === undefined;

/** A visitor's letter lies in the box, so its flag is up. */
export const anyWaits = (letters: readonly Letter[]): boolean => letters.some(waits);

/** The last letter of the creature that was opened here, as the browser keeps it. */
export interface Opened {
  readonly id: number;
  readonly tick: number;
}

export function parseOpened(kept: string | null): Opened | undefined {
  const m = /^(\d+)@(\d+)$/.exec(kept ?? "");
  return m ? { id: Number(m[1]), tick: Number(m[2]) } : undefined;
}

/** How many of the creature's letters nobody opened here yet. */
export function unopened(letters: readonly Letter[], opened: Opened | undefined): number {
  const theirs = letters.filter((l) => l.from === "creature");
  // A world that starts over counts its letters from 1 again. Then the one that was opened is another one, or gone.
  const same = opened && (theirs.find((l) => l.id === opened.id)?.writtenTick ?? opened.tick) === opened.tick && (letters.at(-1)?.id ?? 0) >= opened.id;
  return same ? theirs.filter((l) => l.id > opened.id).length : theirs.length;
}

/** What went wrong with a letter, for the one who wrote it. It is still in the field. */
export function whyNotSent(error: unknown, name: string, waiting: number): string {
  if (!(error instanceof ObserverHttpError)) return "No answer came. Look above whether your letter arrived before you send it again.";
  switch (error.status) {
    case 409: return `The letter box is full. ${name} has ${waiting || "many"} letters to read first, so try again later.`;
    case 404: return "There is no letter box on this island any more.";
    case 403: return "This island takes no letters from this page.";
    case 400: return "The letter box does not take this letter as it is written.";
    case 503: return "The island stands still just now. Try again in a while.";
    default: return "The letter did not go through. Try again in a while.";
  }
}

type Store = Pick<Storage, "getItem" | "setItem">;
interface Post {
  letters(worldId: string): Promise<Letter[]>;
  postLetter(worldId: string, letter: NewLetter): Promise<Letter>;
}

const OPENED = "symbios.letters";
const VISITOR = "symbios.visitor";

/** The box as this page knows it: the letters, which of them are new here, and the way to post one. */
export class Mailbox {
  readonly #post: Post;
  readonly #worldId: string;
  readonly #store: Store;
  readonly #changed: () => void;
  #letters: readonly Letter[] = [];
  #state: "loading" | "failed" | "ready" = "loading";
  #asked = 0;

  constructor(post: Post, worldId: string, store: Store, changed: () => void) {
    this.#post = post;
    this.#worldId = worldId;
    this.#store = store;
    this.#changed = changed;
  }

  get letters(): readonly Letter[] {
    return this.#letters;
  }

  get state(): "loading" | "failed" | "ready" {
    return this.#state;
  }

  get waiting(): boolean {
    return anyWaits(this.#letters);
  }

  get unopened(): number {
    return unopened(this.#letters, parseOpened(this.#store.getItem(OPENED)));
  }

  /** Asks for all letters until they come. With `another`, the world started over, and the known ones are not its. */
  async load(another = false): Promise<void> {
    if (another) this.#letters = [];
    const asked = ++this.#asked;
    try {
      const page = await this.#post.letters(this.#worldId);
      if (asked !== this.#asked) return;
      this.#letters = received(this.#letters, page);
      this.#state = "ready";
    } catch {
      if (asked !== this.#asked) return;
      if (this.#state === "loading") this.#state = "failed";
      setTimeout(() => { if (asked === this.#asked) void this.load(); }, AGAIN);
    }
    this.#changed();
  }

  hear(e: Pick<WorldEvent, "tick" | "payload">): void {
    this.#take(heard(this.#letters, e));
  }

  /** The creature's letters lie open on the page. */
  open(): void {
    const last = this.#letters.findLast((l) => l.from === "creature");
    if (last && this.unopened) this.#store.setItem(OPENED, `${last.id}@${last.writtenTick}`);
  }

  async send(words: string, name: string): Promise<void> {
    const letter = await this.#post.postLetter(this.#worldId, name ? { words, name } : { words });
    this.#take(withLetter(this.#letters, letter));
  }

  get visitor(): string {
    return this.#store.getItem(VISITOR) ?? "";
  }

  set visitor(name: string) {
    this.#store.setItem(VISITOR, name);
  }

  #take(letters: readonly Letter[]): void {
    if (letters === this.#letters) return;
    this.#letters = letters;
    this.#changed();
  }
}

// ---- the card

type Clock = Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay" | "stepMillis">;

type OpenSong = (id: CommandId) => void;

/** Only a creature can attach a single performance to a letter. Never interpret a URL or any markup. */
function invitation(l: Letter) {
  if (l.from !== "creature") return;
  const [body, id, another] = l.words.split("\n\n?song=");
  if (!body?.trim() || id === undefined || another !== undefined) return;
  const command = validate("CommandId", id);
  if (command.ok) return { body, id: command.value };
}

/** One letter as a sheet of paper: the creature's in its own hand, and a visitor's with what became of it. */
export function sheet(l: Letter, name: string, clock: Clock, openSong: OpenSong): HTMLElement {
  const item = el("li", `letter ${l.from satisfies LetterFrom}`);
  const own = l.from === "creature";
  const head = el("p", "who");
  head.append(el("span", own ? "own" : "", own ? name : l.name ?? "You"), el("time", "", upper(islandTime(l.writtenTick, clock))));
  const song = invitation(l);
  item.append(head, el("p", own ? "own words" : "words", song?.body ?? l.words));
  if (song) {
    const foot = el("p", "fate"), hear = el("button");
    hear.type = "button";
    hear.innerHTML = picture("song");
    hear.append(el("span", "", "Hear this tune"));
    hear.onclick = () => openSong(song.id);
    foot.append(hear);
    item.append(foot);
  }
  if (!own) item.append(l.readTick === undefined ? el("p", "fate state waiting", "Waiting to be read") : el("p", "fate state read", `Read on ${islandTime(l.readTick, clock)}`));
  return item;
}

export class LetterCard {
  readonly el = el("section", "card letters");
  readonly #box: Mailbox;
  readonly #clock: Clock;
  readonly #openSong: OpenSong;
  readonly #changed: () => void;
  readonly #log = el("div", "page");
  readonly #list = el("ol");
  readonly #empty = el("p", "soft");
  readonly #form = el("form");
  readonly #to = el("label");
  readonly #words = el("textarea");
  readonly #left = el("span", "soft");
  readonly #name = el("input");
  readonly #send = el("button", "send", "Send");
  readonly #said = el("p", "answer");
  readonly #rule = el("p", "soft");
  readonly #sheets = new Map<number, { letter: Letter; name: string; item: HTMLElement }>();
  #creature = "The creature";
  /** The newest letter is in sight, and stays so until somebody scrolls up. */
  #atEnd = true;
  /** What had the focus before the card took it. */
  #before: Element | null = null;

  constructor(box: Mailbox, clock: Clock, changed: () => void, openSong: OpenSong) {
    this.#openSong = openSong;
    this.#box = box;
    this.#clock = clock;
    this.#changed = changed;
    this.el.hidden = true;
    this.el.setAttribute("aria-label", "Letters");
    const close = el("button", "close");
    close.type = "button";
    close.title = "Close (Esc)";
    close.setAttribute("aria-label", "Close");
    close.innerHTML = picture("close");
    close.onclick = () => { this.open = false; };
    this.#log.setAttribute("role", "log");
    this.#log.setAttribute("aria-label", "Letters, the newest last");
    this.#log.tabIndex = 0;
    this.#log.append(this.#empty, this.#list);
    const log = this.#log;
    log.onscroll = () => { this.#atEnd = log.scrollHeight - log.scrollTop - log.clientHeight < 24; };
    // The card gives room to the cards above it, and takes it back.
    new ResizeObserver(() => { if (this.#atEnd) this.#toEnd(); }).observe(log);

    this.#to.htmlFor = this.#words.id = "letter-words";
    this.#words.name = "words";
    this.#words.rows = 2;
    this.#left.id = "letter-left";
    this.#rule.id = "letter-rule";
    this.#words.setAttribute("aria-describedby", "letter-rule letter-left");
    this.#name.name = "name";
    this.#name.maxLength = MOST_NAME;
    this.#name.autocomplete = "given-name";
    this.#name.placeholder = "Your name, if you like";
    this.#name.setAttribute("aria-label", "Your name, if you like");
    this.#name.value = box.visitor;
    this.#send.type = "submit";
    this.#said.setAttribute("role", "status");
    const top = el("div", "top"), sign = el("div", "sign");
    top.append(this.#to, this.#left);
    sign.append(this.#name, this.#send);
    this.#form.append(top, this.#words, sign, this.#said, this.#rule);
    this.#form.onsubmit = (e) => {
      e.preventDefault();
      void this.#submit();
    };
    this.#words.oninput = () => {
      this.#count();
      if (this.#words.ariaInvalid === "true") this.#tell("");
    };
    this.#words.onkeydown = (e) => {
      if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) this.#form.requestSubmit();
    };
    this.el.onkeydown = (e) => {
      if (e.key !== "Escape" || e.isComposing) return;
      e.stopPropagation();
      this.open = false;
    };
    this.el.append(close, el("h1", "", "Letters"), this.#log, this.#form);
    this.#name.onchange = () => { box.visitor = this.#name.value.trim(); };
    // A letter that came while nobody looked is opened once somebody does.
    document.addEventListener("visibilitychange", () => this.update());
    this.name = this.#creature;
    this.update();
  }

  get open(): boolean {
    return !this.el.hidden;
  }

  set open(v: boolean) {
    if (v === this.open) return;
    const inside = this.el.contains(document.activeElement);
    this.el.hidden = !v;
    if (v) {
      this.#before = document.activeElement;
      const news = this.#box.unopened > 0;
      this.update();
      this.#toEnd();
      // On a phone the field would bring up the keyboard, over the letters.
      (news || matchMedia("(pointer:coarse)").matches ? this.#log : this.#words).focus();
    } else if (inside && this.#before instanceof HTMLElement) this.#before.focus();
    this.#changed();
  }

  /** What the creature calls itself, once that is known. */
  set name(name: string) {
    if (this.#to.textContent && name === this.#creature) return;
    this.#creature = name;
    const it = name === "The creature" ? "the creature" : name;
    this.#to.textContent = `Write to ${it}`;
    this.#rule.textContent = `A letter is no order. ${name} reads it when it next looks into the box, and does as it likes.`;
    this.update();
  }

  /** Shows the letters as the box has them now. A sheet that did not change keeps its element. */
  update(): void {
    const { letters, state } = this.#box;
    this.#empty.hidden = letters.length > 0;
    this.#empty.textContent = {
      loading: "The letters are on their way.",
      failed: "The letters do not come through. The page asks again in a moment.",
      ready: `No letters yet. Write the first one, or wait until ${this.#creature === "The creature" ? "the creature" : this.#creature} has something to say.`,
    }[state];
    let before = this.#list.firstElementChild;
    const kept = new Set(letters.map((l) => l.id));
    for (const [id, { item }] of this.#sheets) {
      if (kept.has(id)) continue;
      if (item === before) before = item.nextElementSibling;
      item.remove();
      this.#sheets.delete(id);
    }
    for (const letter of letters) {
      let s = this.#sheets.get(letter.id);
      if (s?.letter !== letter || s.name !== this.#creature) {
        const item = sheet(letter, this.#creature, this.#clock, this.#openSong);
        if (s) {
          if (s.item === before) before = item;
          s.item.replaceWith(item);
        }
        this.#sheets.set(letter.id, (s = { letter, name: this.#creature, item }));
      }
      if (s.item === before) before = before.nextElementSibling;
      else this.#list.insertBefore(s.item, before);
    }
    if (!this.open) return;
    if (this.#atEnd) this.#toEnd();
    if (!document.hidden) this.#box.open();
  }

  #toEnd(): void {
    this.#atEnd = true;
    this.#log.scrollTop = this.#log.scrollHeight;
  }

  #count(): void {
    const left = MOST_WORDS - lengthOf(this.#words.value);
    this.#left.textContent = left > NEAR_END ? "" : left >= 0 ? `${left} left` : `${-left} too many`;
    this.#left.classList.toggle("warn", left < 0);
  }

  /** `wrong` is a letter that cannot be sent as it is. */
  #tell(text: string, kind: "good" | "wrong" | "failed" | "" = ""): void {
    this.#said.textContent = text;
    this.#said.dataset.kind = kind;
    this.#words.ariaInvalid = kind === "wrong" ? "true" : null;
  }

  async #submit(): Promise<void> {
    if (this.#send.disabled) return;
    const words = this.#words.value.trim(), long = lengthOf(words) - MOST_WORDS;
    if (!words || long > 0) {
      this.#tell(words ? `The letter is ${long} ${long === 1 ? "character" : "characters"} too long.` : "There is nothing in the letter yet.", "wrong");
      this.#words.focus();
      return;
    }
    this.#box.visitor = this.#name.value.trim();
    this.#send.disabled = this.#words.readOnly = true;
    this.#send.textContent = "Sending";
    this.#tell("");
    try {
      await this.#box.send(words, this.#box.visitor);
      this.#words.value = "";
      this.#count();
      this.#tell(`It is in the box. The flag stays up until ${this.#creature === "The creature" ? "the creature" : this.#creature} has read it.`, "good");
      this.#toEnd();
    } catch (e) {
      this.#tell(whyNotSent(e, this.#creature, this.#box.letters.filter(waits).length), "failed");
    } finally {
      this.#send.disabled = this.#words.readOnly = false;
      this.#send.textContent = "Send";
    }
  }
}
