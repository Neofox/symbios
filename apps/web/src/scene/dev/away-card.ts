import type { ClockRules } from "@symbios/contracts";
import { type Goal, howLong, type Line, type Since, type Visit } from "./away.ts";
import { islandTime } from "./mind-panel.ts";
import { el, picture } from "./ui.ts";

/**
 * "While you were away": the lines of away.ts on a card. It comes by itself, so it never asks for the
 * keyboard focus. A title or a name in it is somebody's text, so it goes to the page as text only.
 */

type Clock = Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay" | "stepMillis">;

/** "14 hours, since day 2, 07:40", and how much of it is told if that is not all. */
export function spanWords(visit: Visit, away: number, since: Since, now: number, clock: Clock): string {
  return `${howLong(away)}${since.anew ? "" : `, since ${islandTime(visit.tick, clock)}`}${since.cut === undefined ? "" : `. This is from the last ${howLong(now - since.cut)}.`}`;
}

export class AwayCard {
  readonly el = el("section", "card away");
  readonly #title = el("h1");
  readonly #span = el("p", "soft");
  readonly #list = el("ul");
  readonly #go: (goal: Goal) => void;
  readonly #changed: () => void;
  /** What had the focus before somebody went into the card with the keyboard. */
  #before: EventTarget | null = null;

  constructor(on: { go(goal: Goal): void; changed(): void }) {
    this.#go = on.go;
    this.#changed = on.changed;
    this.el.hidden = true;
    this.#title.id = "away-title";
    this.el.setAttribute("aria-labelledby", this.#title.id);
    const close = el("button", "close");
    close.type = "button";
    close.title = "Close (Esc)";
    close.setAttribute("aria-label", "Close");
    close.innerHTML = picture("close");
    close.onclick = () => { this.open = false; };
    this.el.addEventListener("focusin", ({ relatedTarget }) => { if (!this.el.contains(relatedTarget as Node | null)) this.#before = relatedTarget; });
    this.el.append(close, this.#title, this.#span, this.#list);
  }

  /** There is something that it can tell. */
  get tells(): boolean {
    return this.#list.childElementCount > 0;
  }

  get open(): boolean {
    return !this.el.hidden;
  }

  /** It is open, and nothing else stands in its place: on a phone and in a low window the letters or the tools do. */
  get seen(): boolean {
    return this.open && this.el.checkVisibility();
  }

  set open(v: boolean) {
    if (v === this.open || (v && !this.tells)) return;
    const inside = this.el.contains(document.activeElement);
    this.el.hidden = !v;
    if (!v && inside && this.#before instanceof HTMLElement) this.#before.focus();
    this.#changed();
  }

  /** `first` is for one who was never here before. */
  show(span: string, lines: readonly Line[], first = false): void {
    this.#title.textContent = first ? "What happened lately" : "While you were away";
    this.#span.textContent = span;
    this.#list.textContent = "";
    for (const { words, goal } of lines) {
      const item = el("li"), text = el("span");
      // A name in another script keeps its direction to itself.
      for (const w of words) text.append(typeof w === "string" ? el("span", "", w) : "own" in w ? el("bdi", "own", w.own) : el("bdi", "", w.signed));
      if (goal) {
        const button = el("button"), way = el("span", "way");
        button.type = "button";
        way.innerHTML = picture("grow");
        button.append(text, way);
        button.onclick = () => this.#go(goal);
        item.append(button);
      } else item.append(text);
      this.#list.append(item);
    }
    this.open = true;
  }
}
