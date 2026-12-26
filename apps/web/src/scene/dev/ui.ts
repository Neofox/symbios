/** Small shared parts of the interface: text, pictures, meters, and updates that leave a reader in peace. */

/** Where the cards lie above and below the scene instead of beside it. The same width is in ui.css. */
export const PHONE = "(max-width:760px)";

/** Any text as text. Much of what the cards show was written by a language model. */
export function esc(s: string): string {
  return s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]!);
}

export const upper = (s: string): string => s.charAt(0).toUpperCase() + s.slice(1);

// Pictures are drawn like the island, from square pixels: nine by nine.
const PICTURES = {
  sun: "....#..../.#.....#./...###.../..#####../#.#####.#/..#####../...###.../.#.....#./....#....",
  moon: "...###.../..###..../.###...../.###...../.###...../.####...#/..######./...####../.........",
  cloud: "........./...###.../..#####../.#######./#########/#########/.#######./........./.........",
  rain: "...###.../.#######./#########/#########/........./.#..#..#./.#..#..#./...#..#../...#..#..",
  snow: "...###.../.#######./#########/#########/........./.#...#.../...#...#./.#...#.../...#...#.",
  storm: "...###.../.#######./#########/#########/........./....##.../...###.../....##.../....#....",
  fog: "........./.######../........./..#######/........./#######../........./..######./.........",
  rainbow: "........./..#####../.#.....#./#..###..#/#.#...#.#/#.#...#.#/#.#...#.#/#.#...#.#/.........",
  star: ".......##/......##./.....##../..#.##.../..###..../#####..../..##...../..#....../.........",
  lights: "#...#..../##..##..#/##.###.##/#.#.##.##/#.#..#.##/#..#.#.#./....#..#./....#..../.........",
  food: "....##.../....#..../..##.##../.#######./.#######./.#######./..#####../..##.##../.........",
  water: "....#..../...###.../...###.../..#####../.#######./.#######./.#######./..#####../.........",
  energy: ".....#.../....##.../...##..../..######./....##.../...##..../..##...../..#....../.........",
  follow: "..#...#../..#...#../#.......#/#..###..#/..#####../.#######./.#######./..##.##../.........",
  mind: ".#######./#########/#.##.##.#/#########/.#######./..##...../..#....../........./.........",
  tools: "..##...../#########/..##...../.....##../#########/.....##../..##...../#########/..##.....",
  close: "........./.#.....#./..#...#../...#.#.../....#..../...#.#.../..#...#../.#.....#./.........",
  letter: "........./#########/##.....##/#.#...#.#/#..#.#..#/#...#...#/#.......#/#########/.........",
  song: ".......##/...######/...###..#/...#....#/...#..###/...#..###/.###...../####...../.##......",
  sound: "...#...../..##..#../.###...#./####.#.#./####.#.#./####.#.#./.###...#./..##..#../...#.....",
  silence: "...#...../..##...../.###...../####.#.#./####..#../####.#.#./.###...../..##...../...#.....",
  away: "#########/.#.....#./.#######./..#####../...###.../..#...#../.#.###.#./.#######./#########",
  grow: "........./........./....#..../...###.../..##.##../.##...##./##.....##/........./.........",
} as const;

export type Picture = keyof typeof PICTURES;

/** An element that holds only text, whoever wrote it. */
export function el<K extends keyof HTMLElementTagNameMap>(tag: K, className = "", text = ""): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  if (className) e.className = className;
  if (text) e.textContent = text;
  return e;
}

export function fieldList(rows: readonly (readonly [string, string])[]): string {
  return rows.length ? `<dl>${rows.map(([k, v]) => `<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join("")}</dl>` : "";
}

/** A picture in the colour of the text around it. Whoever uses it says in words what it means. */
export function picture(name: Picture): string {
  const runs = PICTURES[name].split("/").flatMap((row, y) => [...row.matchAll(/#+/g)].map((m) => `M${m.index} ${y}h${m[0].length}v1h-${m[0].length}z`));
  return `<svg class="pic" viewBox="0 0 9 9" aria-hidden="true"><path d="${runs.join("")}"/></svg>`;
}

/** How full something is, as a row of blocks. `share` is 0 to 1, and `text` says it for a screen reader. */
export function meter(label: string, share: number, text: string, state: "good" | "low" | "bad" | "plain" = "plain", blocks = 10): string {
  // A block shows as soon as there is anything, and the last one only when it is all there.
  const full = share <= 0 ? 0 : share >= 1 ? blocks : Math.min(blocks - 1, Math.max(1, Math.round(share * blocks)));
  return `<span class="meter ${state}" role="meter" aria-label="${esc(label)}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${Math.round(share * 100)}" aria-valuetext="${esc(text)}" style="--full:${full};--blocks:${blocks}"></span>`;
}

/** A piece of a card that changes on its own. */
export interface Block {
  readonly key: string;
  readonly html: string;
}

/** The same, built as an element: for a text that nobody can vouch for. It is made anew when `told` changes. */
export interface Piece {
  readonly key: string;
  readonly told: string;
  make(): HTMLElement;
}

const told = new WeakMap<Element, string>();

/**
 * Shows the blocks in their order. One that did not change keeps its element, so a selected text, the
 * keyboard focus and the scroll position survive the next reading.
 */
export function put(host: HTMLElement, blocks: readonly Block[]): void {
  arrange(host, blocks.map(({ key }) => key), (i, el = document.createElement("div")) => {
    const { html } = blocks[i]!;
    if (told.get(el) !== html) {
      el.innerHTML = html;
      told.set(el, html);
    }
    return el;
  });
}

/** Shows the pieces in their order, and like `put` leaves alone what did not change. */
export function lay(host: HTMLElement, pieces: readonly Piece[]): void {
  arrange(host, pieces.map(({ key }) => key), (i, el) => {
    const piece = pieces[i]!;
    if (el && told.get(el) === piece.told) return el;
    const made = piece.make();
    told.set(made, piece.told);
    return made;
  });
}

/** `draw` gets the element that the key had, if any, and gives the one that it has from now on. */
function arrange(host: HTMLElement, keys: readonly string[], draw: (i: number, el?: HTMLElement) => HTMLElement): void {
  const kept = new Map<string, HTMLElement>();
  const wanted = new Set(keys);
  for (const el of [...host.children] as HTMLElement[]) {
    if (wanted.has(el.dataset.key!)) kept.set(el.dataset.key!, el);
    else el.remove();
  }
  let at = host.firstElementChild;
  keys.forEach((key, i) => {
    const was = kept.get(key), el = draw(i, was);
    el.dataset.key = key;
    if (was && was !== el) {
      if (was === at) at = el;
      was.replaceWith(el);
    }
    if (el === at) at = at.nextElementSibling;
    else host.insertBefore(el, at);
  });
}
