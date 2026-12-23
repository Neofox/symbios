import type { CreaturePanel, PanelThought } from "@symbios/contracts";
import { PHONE } from "./ui.ts";

/**
 * The creature's voice over its head in the scene: a bubble for what it says aloud, and a quieter one
 * for what it thinks. The newest thought of its panel is told once, and `again` tells it once more.
 */

export interface Line {
  readonly kind: "said" | "thought";
  readonly text: string;
}

/** Where the head is on the page, in pixels: the middle of its top, and how tall the creature looks. */
export interface Spot {
  readonly x: number;
  readonly y: number;
  readonly tall: number;
}

export interface Rect {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

/** A bubble holds about this many letters, so that it fits above the head from close by. */
const FULL = 110;
const FULL_ON_PHONE = 64;
/** Under this many pixels it is only a dot on the map, and nobody could tell who speaks. */
const NEAR = 24;
/** What happened longer ago than this is no news to someone who opens the page: five minutes of ticks. */
const FRESH_TICKS = 3000;
/** Words that nobody saw for this long, because it was out of the picture, are dropped. */
const STALE_MILLIS = 90_000;

/** Cuts a text into pieces that a bubble can hold: whole sentences where they fit, else whole words. */
export function pieces(text: string, full: number): string[] {
  const out: string[] = [];
  let line = "";
  const add = (part: string) => {
    if (line && line.length + 1 + part.length > full) {
      out.push(line);
      line = "";
    }
    line = line ? `${line} ${part}` : part;
  };
  for (const sentence of text.trim().split(/(?<=[.!?…])\s+/)) {
    if (sentence.length <= full) add(sentence);
    else {
      // A long sentence starts a piece of its own.
      if (line) out.push(line);
      line = "";
      for (const word of sentence.split(/\s+/)) add(word);
    }
  }
  if (line) out.push(line);
  return out;
}

/** How long a piece stays: time to notice it, and then to read it without a hurry. */
export function readingMillis(text: string): number {
  return Math.max(3500, 1800 + text.length * 65);
}

/** What it said aloud comes first, and then what it kept to itself. */
export function linesOf(t: PanelThought, full = FULL): Line[] {
  // A piece that stops in the middle of a sentence says that more is coming.
  const lines = (kind: Line["kind"], words = "") =>
    pieces(words, full).map((text, i, all): Line => ({ kind, text: i < all.length - 1 && !/[.!?…]$/.test(text) ? `${text} …` : text }));
  return [...lines("said", t.said), ...lines("thought", t.text)];
}

const between = (v: number, low: number, high: number) => Math.max(low, Math.min(v, Math.max(low, high)));

export interface Place {
  readonly x: number;
  readonly y: number;
  readonly side: "above" | "left" | "right" | "under";
  /** How far along the bubble's lower edge, or down its side, the head is. */
  readonly tail: number;
}

/**
 * Where the bubble goes: above the head, or beside it when there is no room above, so that it never
 * covers the creature. When the creature fills the picture it goes to the foot, away from the face.
 * It stays inside `free`, the part of the page without cards, and there is no place when that is too small.
 */
export function place(head: Spot, size: { w: number; h: number }, free: Rect): Place | undefined {
  if (free.bottom - free.top < size.h * 1.5) return undefined;
  const gap = 16;
  // Near the top edge it may sit right on the hat.
  if (head.y - size.h >= free.top) {
    const x = between(head.x - size.w / 2, free.left, free.right - size.w);
    return { x, y: between(head.y - size.h - gap, free.top, free.bottom - size.h), side: "above", tail: between(head.x - x, 24, size.w - 24) };
  }
  const half = head.tall * 0.32 + gap;
  const room = { left: head.x - half - free.left, right: free.right - head.x - half };
  const side = room.right >= room.left ? "right" : "left";
  if (room[side] >= size.w) {
    const top = between(head.y + head.tall * 0.12, free.top, free.bottom - size.h);
    return { x: side === "right" ? head.x + half : head.x - half - size.w, y: top, side, tail: between(head.y + head.tall * 0.3 - top, 20, size.h - 20) };
  }
  return { x: between(head.x - size.w / 2, free.left, free.right - size.w), y: free.bottom - size.h, side: "under", tail: 0 };
}

/** Which words are over its head now, each for as long as it takes to read them. */
export class Telling {
  #lines: Line[] = [];
  #left = 0;
  #unseen = 0;

  start(lines: readonly Line[]): void {
    this.#lines = [...lines];
    this.#left = lines[0] ? readingMillis(lines[0].text) : 0;
    this.#unseen = 0;
  }

  /** The line after `millis` more. Only time in which it could be `seen` counts as reading. */
  after(millis: number, seen: boolean): Line | undefined {
    if (seen) {
      this.#left -= millis;
      if (this.#left <= 0) {
        this.#lines.shift();
        this.#left = this.#lines[0] ? readingMillis(this.#lines[0].text) : 0;
      }
    } else if ((this.#unseen += millis) > STALE_MILLIS) this.#lines = [];
    return this.#lines[0];
  }
}

export class Voice {
  readonly #at = document.createElement("div");
  readonly #bubble = document.createElement("div");
  readonly #text = document.createElement("p");
  readonly #telling = new Telling();
  #newest: PanelThought | undefined;
  #wondering = false;
  /** What the bubble holds: a line, or the three cubes of a thought that is still coming. */
  #holds: Line | "cubes" | undefined;
  #size = { w: 0, h: 0 };
  #on = false;
  #near = false;
  #then = 0;
  free: Rect = { left: 0, top: 0, right: 0, bottom: 0 };

  constructor(parent: HTMLElement) {
    this.#at.className = "voice";
    this.#bubble.className = "bubble";
    this.#text.setAttribute("aria-live", "polite");
    this.#bubble.append(this.#text);
    this.#at.append(this.#bubble);
    parent.append(this.#at);
  }

  /** Takes in what the mind showed. A thought that is new is told, unless it is old news to a fresh page or from before its quiet. */
  hear(p: CreaturePanel | undefined): void {
    const panel = p?.panel;
    this.#wondering = p?.presence === "connected" && panel?.asking !== undefined;
    const newest = panel?.thoughts[0];
    if (!newest || (this.#newest && newest.tick === this.#newest.tick && newest.text === this.#newest.text)) return;
    const news = this.#newest !== undefined || (!panel.quiet && panel.tick - newest.tick < FRESH_TICKS);
    this.#newest = newest;
    if (news && p?.presence === "connected") this.again();
  }

  /** Tells its last words from the start. */
  again(): void {
    if (this.#newest) this.#telling.start(linesOf(this.#newest, matchMedia(PHONE).matches ? FULL_ON_PHONE : FULL));
  }

  /** Whether the creature is in the picture, and close enough to hear. */
  get near(): boolean {
    return this.#near;
  }

  /** Moves the bubble with the head. `spot` is missing while the creature is out of the picture. */
  frame(now: number, spot: Spot | undefined): void {
    const holds = this.#telling.after(Math.min(250, now - this.#then), this.#on) ?? (this.#wondering ? "cubes" : undefined);
    this.#then = now;
    const near = (this.#near = spot !== undefined && spot.tall >= NEAR);
    const fresh = near && holds !== undefined && holds !== this.#holds;
    if (fresh) this.#fill(holds);
    const at = near ? place(spot, this.#size, this.free) : undefined;
    const on = at !== undefined && holds !== undefined;
    if (on !== this.#on) this.#bubble.classList.toggle("on", (this.#on = on));
    // It moves on while it fades out.
    if (!at) return;
    this.#at.style.transform = `translate3d(${at.x.toFixed(1)}px,${at.y.toFixed(1)}px,0)`;
    this.#at.style.setProperty("--tail", `${Math.round(at.tail)}px`);
    if (this.#bubble.dataset.side !== at.side) this.#bubble.dataset.side = at.side;
    if (fresh && !matchMedia("(prefers-reduced-motion:reduce)").matches) {
      this.#bubble.animate([{ opacity: 0, translate: "0 6px" }, { opacity: 1, translate: "0 0" }], { duration: 220, easing: "ease-out" });
    }
  }

  #fill(holds: Line | "cubes"): void {
    this.#holds = holds;
    this.#bubble.dataset.kind = holds === "cubes" ? "cubes" : holds.kind;
    if (holds === "cubes") this.#text.innerHTML = '<span class="cubes" role="img" aria-label="Thinking"><i></i><i></i><i></i></span>';
    else this.#text.textContent = holds.text;
    // The only time that the layout is read: when the words change. The bubble closes around the longest line.
    this.#text.style.width = "";
    const words = document.createRange();
    words.selectNodeContents(this.#text);
    this.#text.style.width = `${Math.ceil(words.getBoundingClientRect().width)}px`;
    this.#size = { w: this.#bubble.offsetWidth, h: this.#bubble.offsetHeight };
  }
}
