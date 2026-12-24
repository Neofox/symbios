import type { Entity, PaintRow, Work, WorkKind } from "@symbios/contracts";
import { BOTTLE, kindOf, PIGMENTS, shapeGrid, pictureGrid } from "../render/works.ts";
import type { VoxelGrid } from "../voxel/grid.ts";
import { el, PHONE, picture } from "./ui.ts";

/** What the creature made, seen large: the words on their board, the picture on its cloth, a carving to turn around and a book to leaf through. */

const WHAT: Record<WorkKind, string> = { words: "A sign", picture: "A picture", shape: "A carving", pages: "A book" };
const FLAG = "furniture.flag";

/** The heading and the line under it. A title is somebody's text, like the words. `on` is the item that bears it. */
export function caption(work: Work, maker: string, on?: string): { title: string; by: string } {
  if (on === BOTTLE) return { title: work.title ?? "A letter in a bottle", by: "Nobody knows who wrote it" };
  const kind = kindOf(work);
  const what = on === FLAG ? "A flag" : kind ? WHAT[kind] : "A work";
  return work.title ? { title: work.title, by: `${what} by ${maker}` } : { title: what, by: `by ${maker}` };
}

/** One canvas pixel a cell. The page scales it up without smoothing. */
function paint(rows: readonly PaintRow[]): HTMLCanvasElement {
  const grid = pictureGrid(rows);
  const canvas = el("canvas", "cells");
  canvas.width = grid.sx;
  canvas.height = grid.sy;
  canvas.style.setProperty("--across", String(grid.sx));
  canvas.style.setProperty("--down", String(grid.sy));
  const g = canvas.getContext("2d")!;
  for (let y = 0; y < grid.sy; y++) {
    for (let x = 0; x < grid.sx; x++) {
      const c = grid.get(x, y, 0);
      if (!c) continue;
      g.fillStyle = PIGMENTS.get(c).hex;
      g.fillRect(x, grid.sy - 1 - y, 1, 1);
    }
  }
  return canvas;
}

export interface Face {
  readonly pigment: number;
  /** Which way it looks: along x, up, or along z. */
  readonly side: "x" | "y" | "z";
  /** Its corners in cells from the middle of the shape. */
  readonly corners: readonly (readonly [x: number, y: number, z: number])[];
}

/**
 * The faces that an eye above and in front of the shape can see, the farthest first, when the shape is
 * turned by `yaw`. Cells of one size on a grid hide each other in this order from any side.
 */
export function facesSeen(grid: VoxelGrid, yaw: number): Face[] {
  // Where the eye is, on the shape's own axes.
  const ex = -Math.sin(yaw), ez = Math.cos(yaw);
  const dx = ex >= 0 ? 1 : -1, dz = ez >= 0 ? 1 : -1;
  const out: Face[] = [];
  const from = (step: number, n: number) => (step > 0 ? 0 : n - 1);
  const mx = grid.sx / 2, my = grid.sy / 2, mz = grid.sz / 2;
  for (let y = 0; y < grid.sy; y++)
    for (let z = from(dz, grid.sz); z >= 0 && z < grid.sz; z += dz)
      for (let x = from(dx, grid.sx); x >= 0 && x < grid.sx; x += dx) {
        const pigment = grid.get(x, y, z);
        if (!pigment) continue;
        const x0 = x - mx, y0 = y - my, z0 = z - mz, x1 = x0 + 1, y1 = y0 + 1, z1 = z0 + 1;
        const sx = dx > 0 ? x1 : x0, sz = dz > 0 ? z1 : z0;
        if (!grid.get(x + dx, y, z)) out.push({ pigment, side: "x", corners: [[sx, y0, z0], [sx, y1, z0], [sx, y1, z1], [sx, y0, z1]] });
        if (!grid.get(x, y, z + dz)) out.push({ pigment, side: "z", corners: [[x0, y0, sz], [x0, y1, sz], [x1, y1, sz], [x1, y0, sz]] });
        if (!grid.get(x, y + 1, z)) out.push({ pigment, side: "y", corners: [[x0, y1, z0], [x0, y1, z1], [x1, y1, z1], [x1, y1, z0]] });
      }
  return out;
}

function shade(hex: string, light: number): string {
  const v = Number.parseInt(hex.slice(1), 16);
  const [r, g, b] = [v >> 16, (v >> 8) & 255, v & 255].map((c) => Math.round(Math.min(255, c * light)));
  return `rgb(${r} ${g} ${b})`;
}

const PITCH = 0.5;
/** Radians a second that a carving turns by itself. */
const TURNING = 0.35;

/** A carving that turns slowly, until somebody turns it by hand. */
class Turntable {
  readonly canvas = el("canvas", "carved");
  readonly #grid: VoxelGrid;
  #yaw = -0.6;
  #turning = !matchMedia("(prefers-reduced-motion:reduce)").matches;
  #then = 0;
  #frame = 0;

  constructor(layers: readonly (readonly PaintRow[])[]) {
    this.#grid = shapeGrid(layers);
    const { canvas } = this;
    canvas.tabIndex = 0;
    canvas.setAttribute("role", "img");
    canvas.setAttribute("aria-label", "The carving. The left and right arrows turn it.");
    canvas.title = "Drag to turn it";
    canvas.onpointerdown = (e) => {
      canvas.setPointerCapture(e.pointerId);
      this.#turning = false;
    };
    canvas.onpointermove = (e) => { if (canvas.hasPointerCapture(e.pointerId)) this.#turn(e.movementX * 0.011); };
    canvas.onkeydown = (e) => {
      const way = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
      if (!way) return;
      e.preventDefault();
      this.#turning = false;
      this.#turn(way * 0.2);
    };
  }

  #turn(by: number): void {
    this.#yaw += by;
    this.draw();
  }

  start(): void {
    this.draw();
    const loop = (now: number) => {
      if (this.#turning && this.#then) this.#turn(Math.min(0.1, (now - this.#then) / 1000) * TURNING);
      this.#then = now;
      this.#frame = requestAnimationFrame(loop);
    };
    this.#frame = requestAnimationFrame(loop);
  }

  stop(): void {
    cancelAnimationFrame(this.#frame);
  }

  draw(): void {
    const { canvas } = this, grid = this.#grid;
    const side = canvas.clientWidth || 360, dense = Math.min(2, devicePixelRatio || 1);
    if (canvas.width !== Math.round(side * dense)) canvas.width = canvas.height = Math.round(side * dense);
    const g = canvas.getContext("2d")!;
    const cos = Math.cos(this.#yaw), sin = Math.sin(this.#yaw), up = Math.cos(PITCH), over = Math.sin(PITCH);
    // It fits at every turn, so that it does not grow and shrink while it turns.
    const across = Math.hypot(grid.sx, grid.sz), tall = grid.sy * up + across * over;
    const cell = (canvas.width * 0.9) / Math.max(across, tall);
    g.setTransform(1, 0, 0, 1, canvas.width / 2, canvas.height / 2);
    g.clearRect(-canvas.width / 2, -canvas.height / 2, canvas.width, canvas.height);
    // The light comes from the left, over the eye's shoulder. A side is brighter the more it looks there.
    const facing = { x: Math.abs(sin), z: Math.abs(cos) };
    const leftward = { x: -Math.sign(sin || 1) * -cos, z: -sin * Math.sign(cos || 1) };
    const light = { y: 1.08, x: 0.74 + 0.12 * facing.x + 0.1 * leftward.x, z: 0.74 + 0.12 * facing.z + 0.1 * leftward.z };
    const colours = PIGMENTS.entries.map((p) => ({ x: shade(p.hex, light.x), y: shade(p.hex, light.y), z: shade(p.hex, light.z) }));
    g.lineWidth = dense * 0.6;
    g.lineJoin = "round";
    for (const { pigment, side: s, corners } of facesSeen(grid, this.#yaw)) {
      g.beginPath();
      for (const [x, y, z] of corners) {
        const right = x * cos + z * sin, near = z * cos - x * sin;
        g.lineTo(right * cell, (near * over - y * up) * cell);
      }
      g.closePath();
      // The thin edge closes the seams between two faces.
      g.fillStyle = g.strokeStyle = colours[pigment]![s];
      g.fill();
      g.stroke();
    }
  }
}

/** The pages that lie open together, by their places in the book: a spread, or a single one on a narrow screen. */
export function spreadAt(place: number, count: number, wide: boolean): number[] {
  const first = Math.max(0, Math.min(wide ? place - (place % 2) : place, count - 1));
  return wide ? [first, first + 1] : [first];
}

/** A book, open at some of its pages. One turns them with the buttons or the arrow keys. */
class Leaves {
  readonly el = el("div", "leaves");
  readonly #book = el("div", "book");
  readonly #told = el("p", "soft");
  readonly #back = el("button", "", "Back");
  readonly #on = el("button", "", "Next page");
  readonly #wide = !matchMedia(PHONE).matches;
  readonly #pages: readonly string[];
  /** The first page that lies open, counted from 0. */
  place: number;

  constructor(pages: readonly string[], place: number) {
    this.#pages = pages;
    this.place = place;
    this.#back.type = this.#on.type = "button";
    this.#back.onclick = () => this.turn(-1);
    this.#on.onclick = () => this.turn(1);
    this.#told.setAttribute("aria-live", "polite");
    const bar = el("div", "bar");
    bar.append(this.#back, this.#told, this.#on);
    this.el.append(this.#book, bar);
    this.turn(0);
  }

  turn(by: number): void {
    const step = this.#wide ? 2 : 1, count = this.#pages.length;
    const goal = this.place + by * step;
    if (goal >= 0 && goal < count) this.place = goal;
    const open = spreadAt(this.place, count, this.#wide);
    this.place = open[0]!;
    this.#book.replaceChildren(...open.map((i) => {
      const text = this.#pages[i] ?? "", page = el("p", "own page", text);
      page.style.setProperty("--long", String(text.length));
      if (i < count) page.dataset.number = String(i + 1);
      return page;
    }));
    const there = open.filter((i) => i < count).map((i) => i + 1);
    this.#told.textContent = `${there.length > 1 ? `Pages ${there.join(" and ")}` : `Page ${there[0]}`} of ${count}`;
    this.#back.disabled = this.place === 0;
    this.#on.disabled = this.place + step >= count;
    this.el.dataset.single = String(count <= step);
  }
}

export class WorkView {
  /** It hangs beside the cards, so that it can be seen while they are hidden. */
  readonly #root = el("div", "hud");
  readonly #dialog = el("dialog", "card work");
  readonly #shown = el("div", "shown");
  readonly #title = el("h1", "own");
  readonly #by = el("p", "soft");
  #id: string | undefined;
  #work: Work | undefined;
  #key = "";
  #table: Turntable | undefined;
  #leaves: Leaves | undefined;

  constructor(parent: HTMLElement) {
    const d = this.#dialog;
    const close = el("button", "close");
    close.type = "button";
    close.title = "Close (Esc)";
    close.setAttribute("aria-label", "Close");
    close.innerHTML = picture("close");
    close.onclick = () => d.close();
    this.#title.id = "work-title";
    d.setAttribute("aria-labelledby", this.#title.id);
    d.append(close, this.#shown, this.#title, this.#by);
    d.setAttribute("closedby", "any");
    if (!("closedBy" in HTMLDialogElement.prototype)) {
      // Safari does not know it yet. Press and release outside, so that a drag that ends there closes nothing.
      const outside = (e: PointerEvent) => {
        const r = (d as HTMLDialogElement).getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      let pressed = false;
      (d as HTMLDialogElement).addEventListener("pointerdown", (e) => { pressed = outside(e); });
      (d as HTMLDialogElement).addEventListener("pointerup", (e) => { if (pressed && outside(e)) (d as HTMLDialogElement).close(); });
    }
    d.addEventListener("close", () => {
      this.#table?.stop();
      this.#table = this.#leaves = this.#id = this.#work = undefined;
      this.#key = "";
      this.#shown.replaceChildren();
    });
    d.addEventListener("keydown", (e) => {
      const way = { ArrowLeft: -1, ArrowRight: 1 }[(e as KeyboardEvent).key];
      if (way) this.#leaves?.turn(way);
    });
    this.#root.append(d);
    parent.append(this.#root);
  }

  get open(): boolean {
    return this.#dialog.open;
  }

  show(e: Entity, maker: string): void {
    const { work } = e;
    // The click that asks for it must be over first, or it counts as one beside the dialog and closes it again.
    if (work) setTimeout(() => {
      this.#id = e.id;
      if (!this.open) this.#dialog.showModal();
      this.#fill(work, maker, e.placedItemType);
    });
  }

  /** Follows the work while it is looked at. When it is gone, so is the view. */
  update(entities: ReadonlyMap<string, Entity>, maker: string): void {
    if (!this.open || !this.#id) return;
    const e = entities.get(this.#id), work = e?.work;
    if (work) this.#fill(work, maker, e.placedItemType);
    else this.#dialog.close();
  }

  #fill(work: Work, maker: string, on: string | undefined): void {
    const { title, by } = caption(work, maker, on);
    this.#title.textContent = title;
    this.#by.textContent = by;
    if (work === this.#work) return;
    this.#work = work;
    const key = JSON.stringify(work);
    if (key === this.#key) return;
    this.#key = key;
    this.#table?.stop();
    this.#table = undefined;
    // Whoever reads while a page is added stays where it is.
    const place = this.#leaves?.place ?? 0;
    this.#leaves = undefined;
    this.#dialog.dataset.kind = on === FLAG ? "flag" : kindOf(work) ?? "";
    this.#shown.replaceChildren();
    if (work.words) {
      const board = el("p", on === BOTTLE ? "own sheet" : "own board", work.words);
      board.style.setProperty("--long", String(work.words.length));
      this.#shown.append(board);
    }
    if (work.picture) {
      const canvas = paint(work.picture);
      canvas.setAttribute("role", "img");
      canvas.setAttribute("aria-label", title);
      const cloth = el("div", "cloth");
      cloth.append(canvas);
      this.#shown.append(cloth);
    }
    if (work.pages) {
      this.#leaves = new Leaves(work.pages, place);
      this.#shown.append(this.#leaves.el);
    }
    if (work.shape) {
      this.#table = new Turntable(work.shape);
      this.#shown.append(this.#table.canvas);
      this.#table.start();
    }
  }
}
