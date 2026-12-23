import type { DeskFile, DeskRefusal, DeskTask, PanelDesk, PanelDeskLine } from "@symbios/contracts";
import { el, lay } from "./ui.ts";

/**
 * What the creature does at its machine, for reading along: what it is making, what it typed, what the
 * screen showed and which files it has. A language model wrote the one half of this and some program the
 * other, so all of it is put in as text and none of it as markup, not even as escaped markup.
 */

const DID: Record<DeskTask, string> = { run: "Typed", write: "Wrote a file", read: "Opened a file", open: "Read a page of the internet", publish: "Published its folder" };
const REFUSED: Record<DeskRefusal, string> = {
  off: "The machine did not run", late: "It took too long and was stopped", limit: "That was enough for one day", unusable: "The machine cannot do that", not_allowed: "That did not go through",
};

/**
 * Such a text as it may be seen. Line breaks and tabs stay. Any other control character, and any that turns
 * the direction of the writing around, is shown as a sign.
 */
export function plain(text: string): string {
  return text.replace(/\r\n?/g, "\n").replace(/[\u0000-\u0008\u000b-\u001f\u007f-\u009f\u061c\u200e\u200f\u2028-\u202e\u2066-\u2069]/g,
    (c) => (c < " " ? String.fromCharCode(0x2400 + c.charCodeAt(0)) : c === "\u007f" ? "\u2421" : "\ufffd"));
}

/** The size of a file in words. */
export function sizeOf(bytes: number): string {
  if (bytes < 1000) return bytes === 1 ? "1 byte" : `${bytes} bytes`;
  const [n, unit] = bytes < 999_500 ? [bytes / 1e3, "kB"] : bytes < 999_500_000 ? [bytes / 1e6, "MB"] : [bytes / 1e9, "GB"];
  return `${n < 9.95 ? n.toFixed(1) : Math.round(n)} ${unit}`;
}

/** What went wrong, or nothing. */
export function troubleOf({ exit, refused }: Pick<PanelDeskLine, "exit" | "refused">): string | undefined {
  return refused ? REFUSED[refused] : exit ? `It ended with an error (${exit})` : undefined;
}

/** One thing that it did: when, what came of it, and the piece of the screen with it. */
function entry(line: PanelDeskLine, when: string): HTMLElement {
  const item = el("li", line.do), head = el("p", "line"), screen = el("div", "console");
  head.append(el("time", "", when), el("span", "", DID[line.do]));
  const trouble = troubleOf(line), shown = plain(line.shown).replace(/\n+$/, "");
  if (trouble) head.append(el("span", "state trouble", trouble));
  screen.append(el("pre", "typed", plain(line.typed)));
  if (shown) screen.append(el("pre", "shown", shown));
  // It scrolls inside when it is long, and so the keyboard must get there.
  screen.tabIndex = 0;
  screen.setAttribute("role", "group");
  screen.setAttribute("aria-label", `The screen, ${when}`);
  item.append(head, screen);
  if (line.do === "run" && !shown && !trouble) item.append(el("p", "soft", "The screen showed nothing."));
  return item;
}

function file({ path, bytes }: DeskFile): HTMLElement {
  const item = el("li");
  item.append(el("code", "", plain(path).replace(/[\n\t]/g, "\ufffd")), el("span", "", sizeOf(bytes)));
  return item;
}

/** The page of the machine. What did not change keeps its element, so nobody loses the place where they read. */
export class DeskPage {
  readonly #there = el("span");
  readonly #strokes = el("span");
  readonly #making = el("p");
  readonly #lines = el("ol", "typing");
  readonly #files = el("ul", "files");
  readonly #count = el("span");
  readonly #noLines = el("p", "soft", "It has not typed anything yet.");
  readonly #noFiles = el("p", "soft", "It has no files yet.");

  constructor(host: HTMLElement) {
    const section = (title: HTMLElement | string, ...parts: HTMLElement[]) => {
      const s = el("section"), h = typeof title === "string" ? el("h2", "", title) : title;
      s.append(h, ...parts);
      return s;
    };
    const state = el("p", "line"), files = el("h2");
    state.append(this.#there, this.#strokes);
    files.append(el("span", "name", "Its files "), this.#count);
    host.append(state, section("What it is making there", this.#making), section("What it typed, the newest first", this.#lines, this.#noLines), section(files, this.#files, this.#noFiles));
  }

  /** `when` tells a moment of the island in words. */
  show({ there, making, lines, files, strokes }: PanelDesk, when: (tick: number) => string): void {
    say(this.#there, there ? "It sits there now" : "It is somewhere else now", `state ${there ? "running" : "paused"}`);
    say(this.#strokes, strokes ? `Typed ${strokes === 1 ? "once" : `${strokes.toLocaleString("en-US")} times`} so far` : "");
    say(this.#making, making ?? "It has not said what.", making === undefined ? "soft" : "own");
    const seen = new Map<number, number>();
    lay(this.#lines, lines.map((line) => {
      const nth = (seen.get(line.tick) ?? 0) + 1, at = when(line.tick);
      seen.set(line.tick, nth);
      return { key: `${line.tick} ${nth}`, told: JSON.stringify([at, line]), make: () => entry(line, at) };
    }));
    lay(this.#files, files.map((f) => ({ key: f.path, told: String(f.bytes), make: () => file(f) })));
    say(this.#count, files.length ? String(files.length) : "");
    this.#noLines.hidden = lines.length > 0;
    this.#noFiles.hidden = files.length > 0;
  }
}

/** Puts words into an element, unless they are there already: a selected text stays selected. */
function say(e: HTMLElement, text: string, className = e.className): void {
  if (e.textContent !== text) e.textContent = text;
  if (e.className !== className) e.className = className;
}
