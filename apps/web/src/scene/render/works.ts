import type { PaintRow, Work, WorkKind } from "@symbios/contracts";
import { BufferAttribute, BufferGeometry, CanvasTexture, Group, LinearMipmapLinearFilter, Mesh, PlaneGeometry, SRGBColorSpace } from "three";
import { VoxelGrid } from "../voxel/grid.ts";
import { meshVoxels } from "../voxel/mesher.ts";
import { buildPalette } from "../voxel/palette.ts";
import { shadesLamps } from "./lamp-rig.ts";
import { letteringMaterial, voxelMaterial } from "./materials.ts";

/**
 * What a creature wrote, painted or carved, drawn in the place that its object has for it: words as
 * paint on a board, a picture as a thin coat of coloured cells, and a carving as voxels of its own.
 * All of it takes the island's light like every other voxel. Whoever draws a work disposes of it.
 */

/** The contract's fourteen pigments, each under its letter, in shades that sit well beside the island's own. */
export const PIGMENTS = buildPalette({
  paletteId: "palette.pigments",
  version: 1,
  colors: [
    { name: "k", hex: "#2b2724" }, { name: "w", hex: "#fbf7ec" }, { name: "s", hex: "#969a9e" }, { name: "n", hex: "#7a5434" },
    { name: "t", hex: "#d8b487" }, { name: "r", hex: "#c93b45" }, { name: "o", hex: "#e0873a" }, { name: "y", hex: "#f3d24c" },
    { name: "g", hex: "#7fb45c" }, { name: "d", hex: "#3c6b47" }, { name: "c", hex: "#93cbe2" }, { name: "b", hex: "#3f73b8" },
    { name: "v", hex: "#8b68bd" }, { name: "p", hex: "#ec93b6" },
  ],
});
const BARE = ".";

/** The ink on a sign, and the thin wash of lime under it that keeps it readable in the shade. */
const INK = "#3a2112";
const WASH = "rgb(246 233 200 / 58%)";
/** Metres that a board, an easel's cloth and a plinth have for a work. */
const BOARD = { width: 15 / 16, height: 10 / 16 };
/** Bare wood around the wash is the board's own. This much of the wash stays free around the words. */
const MARGIN = 0.03;
const CLOTH = 14 / 16;
const PLINTH = 0.85;
/** Few cells do not swell to fill the place: a cell is at most this wide, in metres. */
const LARGEST_PAINTED = 0.125;
const LARGEST_CARVED = 0.17;
/** How thick paint lies. */
const PAINT_METERS = 0.012;
/** Of the sign's picture, for each metre of the board. */
const PIXELS_PER_METER = 1024;
const LARGEST_LETTERS = 150;
const SMALLEST_LETTERS = 24;
const LEADING = 1.2;

/**
 * The part of an asset that carries each kind of work, and the point where it goes (assets/source/props). An
 * asset without that point shows its work in another way: the cloth of a flag (wind.ts), an open book, and a
 * bottle, whose letter one reads only close up.
 */
export const PLACE: Readonly<Record<WorkKind, string>> = { words: "face", picture: "face", shape: "top", pages: "pages" };

/** What bears words that nobody signed: a letter in a bottle, and a map to something that somebody hid. */
export const BOTTLE = "curio.bottle", MAP = "curio.map";

export const kindOf = (w: Work): WorkKind | undefined => (w.shape ? "shape" : w.picture ? "picture" : w.pages ? "pages" : w.words ? "words" : undefined);

const widest = (rows: readonly PaintRow[]) => Math.max(...rows.map((r) => r.length));

/** One cell deep, and seen from the front: the first row on top. */
export function pictureGrid(rows: readonly PaintRow[]): VoxelGrid {
  const grid = new VoxelGrid(widest(rows), rows.length, 1);
  rows.forEach((row, y) => [...row].forEach((c, x) => c !== BARE && grid.set(x, rows.length - 1 - y, 0, PIGMENTS.index(c))));
  return grid;
}

/** The first layer at the bottom, and each layer's first row at the back. */
export function shapeGrid(layers: readonly (readonly PaintRow[])[]): VoxelGrid {
  const grid = new VoxelGrid(Math.max(...layers.map(widest)), layers.length, Math.max(...layers.map((l) => l.length)));
  layers.forEach((rows, y) => rows.forEach((row, z) => [...row].forEach((c, x) => c !== BARE && grid.set(x, y, z, PIGMENTS.index(c)))));
  return grid;
}

/** The size of a cell with which the grid fits a cube of `side` metres. */
export function cellMeters(grid: VoxelGrid, side: number, largest: number): number {
  return Math.min(largest, side / Math.max(grid.sx, grid.sy, grid.sz));
}

function voxelMesh(grid: VoxelGrid, cell: number, pivot: [number, number, number]): Mesh {
  const data = meshVoxels(grid, PIGMENTS, { voxelSize: cell, pivotVoxel: pivot });
  const geometry = new BufferGeometry();
  geometry.setAttribute("position", new BufferAttribute(data.positions, 3));
  geometry.setAttribute("color", new BufferAttribute(data.colors, 3));
  geometry.setIndex(new BufferAttribute(data.indices, 1));
  const mesh = new Mesh(geometry, voxelMaterial({ fx: false }));
  mesh.receiveShadow = true;
  return mesh;
}

export interface Lettering {
  /** Pixels from one line to the next are LEADING times this. */
  readonly size: number;
  readonly lines: readonly string[];
}

/** A word as its letters, each with its width in letters of size 1. */
interface Word {
  readonly letters: readonly string[];
  readonly widths: readonly number[];
  readonly width: number;
}

const letters = new Intl.Segmenter(undefined, { granularity: "grapheme" });

/** Breaks the words into lines of at most `width`. A word that is longer than a line is cut, and `cuts` counts how often. */
function wrap(paragraphs: readonly (readonly Word[])[], width: number, space: number): { lines: string[]; cuts: number } {
  const lines: string[] = [];
  let cuts = 0;
  for (const words of paragraphs) {
    let line = "", used = 0;
    for (const word of words) {
      if (line && used + space + word.width > width) {
        lines.push(line);
        line = "";
      }
      if (line) {
        line += ` ${word.letters.join("")}`;
        used += space + word.width;
        continue;
      }
      used = 0;
      word.letters.forEach((c, i) => {
        if (line && used + word.widths[i]! > width) {
          lines.push(line);
          line = "";
          used = 0;
          cuts++;
        }
        line += c;
        used += word.widths[i]!;
      });
    }
    lines.push(line);
  }
  return { lines, cuts };
}

/**
 * The largest letters with which the words fit the board, in lines of about the same length.
 * `measure` gives the width of a text in letters of size 1.
 */
export function letter(text: string, board: { width: number; height: number }, measure: (s: string) => number): Lettering {
  // Measured once each: a text without spaces would ask for thousands of widths otherwise.
  const known = new Map<string, number>();
  const widthOf = (c: string) => {
    let w = known.get(c);
    if (w === undefined) known.set(c, (w = measure(c)));
    return w;
  };
  const split = (t: string) => t.split("\n").map((p) => p.trim().split(/\s+/).map((word): Word => {
    const all = Array.from(letters.segment(word), (g) => g.segment), widths = all.map(widthOf);
    return { letters: all, widths, width: widths.reduce((a, w) => a + w, 0) };
  }));
  const space = widthOf(" ");
  let words = split(text.trim());
  const at = (size: number) => wrap(words, board.width / size, space);
  const fits = (size: number) => at(size).lines.length * size * LEADING <= board.height;
  // A list of very many short lines runs on instead of getting too small to read.
  if (!fits(SMALLEST_LETTERS)) words = split(text.trim().replaceAll("\n", " "));
  let size = LARGEST_LETTERS;
  while (size > 1 && !fits(size)) size--;
  // Rather somewhat smaller letters than a word in two pieces. A text without spaces is cut anywhere.
  const whole = Math.floor(board.width / Math.max(...words.flat().map((w) => w.width)));
  if (whole < size && whole >= size / 2) size = whole;
  const { lines, cuts } = at(size);
  // The narrowest column that takes no more lines, and cuts no more words.
  let narrow = 0, wide = board.width / size;
  for (let i = 0; i < 12; i++) {
    const middle = (narrow + wide) / 2, column = wrap(words, middle, space);
    if (column.lines.length > lines.length || column.cuts > cuts) narrow = middle;
    else wide = middle;
  }
  return { size, lines: wrap(words, wide, space).lines };
}

/** The typeface of its own words, as ui.css has it. */
const HAND = 'Superclarendon,Rockwell,"Roboto Slab",ui-serif,Georgia,serif';

function letteringTexture(words: string): CanvasTexture {
  const canvas = document.createElement("canvas");
  const width = (canvas.width = Math.round(BOARD.width * PIXELS_PER_METER)), height = (canvas.height = Math.round(BOARD.height * PIXELS_PER_METER));
  const g = canvas.getContext("2d")!;
  // Its corners are notched like everything on this island.
  const notch = PIXELS_PER_METER / 32, margin = MARGIN * PIXELS_PER_METER;
  g.fillStyle = WASH;
  g.fillRect(notch, 0, width - 2 * notch, height);
  g.fillRect(0, notch, notch, height - 2 * notch);
  g.fillRect(width - notch, notch, notch, height - 2 * notch);
  g.font = `700 100px ${HAND}`;
  const { size, lines } = letter(words, { width: width - 2 * margin, height: height - margin }, (s) => g.measureText(s).width / 100);
  g.font = `700 ${size}px ${HAND}`;
  g.fillStyle = INK;
  g.textAlign = "center";
  g.textBaseline = "middle";
  const step = size * LEADING, top = (height - step * lines.length) / 2;
  lines.forEach((line, i) => g.fillText(line, width / 2, top + step * (i + 0.53)));
  const texture = new CanvasTexture(canvas);
  texture.colorSpace = SRGBColorSpace;
  texture.minFilter = LinearMipmapLinearFilter;
  texture.anisotropy = 8;
  return texture;
}

function drawWords(words: string): { mesh: Mesh; dispose(): void } {
  const texture = letteringTexture(words);
  const material = letteringMaterial(texture);
  const geometry = new PlaneGeometry(BOARD.width, BOARD.height);
  // The voxels' shader wants a colour at every corner.
  geometry.setAttribute("color", new BufferAttribute(new Float32Array(12).fill(1), 3));
  const mesh = new Mesh(geometry, material);
  mesh.position.z = 0.002;
  mesh.receiveShadow = true;
  return {
    mesh,
    dispose() {
      texture.dispose();
      material.dispose();
      geometry.dispose();
    },
  };
}

function drawPicture(rows: readonly PaintRow[]): Mesh {
  const grid = pictureGrid(rows);
  const cell = cellMeters(grid, CLOTH, LARGEST_PAINTED);
  const mesh = voxelMesh(grid, cell, [grid.sx / 2, grid.sy / 2, 0]);
  mesh.scale.z = PAINT_METERS / cell;
  return mesh;
}

function drawShape(layers: readonly (readonly PaintRow[])[]): Mesh {
  const grid = shapeGrid(layers);
  const mesh = voxelMesh(grid, cellMeters(grid, PLINTH, LARGEST_CARVED), [grid.sx / 2, 0, grid.sz / 2]);
  mesh.castShadow = true;
  return mesh;
}

export interface DrawnWork {
  readonly group: Group;
  dispose(): void;
}

/** Draws the work. `place` puts a kind's mesh where its object has the place for it, or nowhere. */
export function drawWork(work: Work, place: (kind: WorkKind) => { x: number; y: number; z: number } | undefined): DrawnWork {
  const group = new Group();
  group.name = "work";
  const ends: (() => void)[] = [];
  const put = (kind: WorkKind, draw: () => { mesh: Mesh; dispose(): void }) => {
    const at = place(kind);
    if (!at) return;
    const { mesh, dispose } = draw();
    mesh.name = kind;
    const spot = new Group();
    spot.position.set(at.x, at.y, at.z);
    spot.add(mesh);
    group.add(spot);
    ends.push(dispose);
  };
  // The voxels' material is everybody's, and stays.
  const voxels = (mesh: Mesh) => ({ mesh, dispose: () => mesh.geometry.dispose() });
  if (work.words) put("words", () => drawWords(work.words!));
  if (work.picture) put("picture", () => voxels(drawPicture(work.picture!)));
  if (work.shape) put("shape", () => voxels(drawShape(work.shape!)));
  shadesLamps(group);
  return {
    group,
    dispose() {
      group.removeFromParent();
      for (const end of ends) end();
    },
  };
}
