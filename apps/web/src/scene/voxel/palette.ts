import paletteSource from "../../../../../assets/source/palette.json" with { type: "json" };

export interface PaletteEntry {
  index: number;
  name: string;
  hex: string;
  /** Linear-light RGB, 0..1 (glTF vertex colors are linear). */
  linear: [number, number, number];
  sway: number;
  emissive: number;
}

export interface Palette {
  id: string;
  version: number;
  entries: PaletteEntry[];
  /** Name → index (1-based; 0 is empty). */
  index(name: string): number;
  get(index: number): PaletteEntry;
}

function srgbToLinear(c: number): number {
  return c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
}

export function hexToLinear(hex: string): [number, number, number] {
  const v = Number.parseInt(hex.slice(1), 16);
  return [srgbToLinear(((v >> 16) & 255) / 255), srgbToLinear(((v >> 8) & 255) / 255), srgbToLinear((v & 255) / 255)];
}

interface PaletteJson {
  paletteId: string;
  version: number;
  colors: { name: string; hex: string; sway?: number; emissive?: number }[];
}

export function buildPalette(src: PaletteJson): Palette {
  const entries: PaletteEntry[] = [
    { index: 0, name: "empty", hex: "#000000", linear: [0, 0, 0], sway: 0, emissive: 0 },
  ];
  const byName = new Map<string, number>();
  for (const c of src.colors) {
    if (!/^#[0-9a-f]{6}$/i.test(c.hex)) throw new Error(`palette: bad hex ${c.hex} for ${c.name}`);
    if (byName.has(c.name)) throw new Error(`palette: duplicate ${c.name}`);
    const index = entries.length;
    if (index > 255) throw new Error("palette: more than 255 colors");
    byName.set(c.name, index);
    entries.push({ index, name: c.name, hex: c.hex, linear: hexToLinear(c.hex), sway: c.sway ?? 0, emissive: c.emissive ?? 0 });
  }
  return {
    id: src.paletteId,
    version: src.version,
    entries,
    index(name: string): number {
      const i = byName.get(name);
      if (i === undefined) throw new Error(`palette: unknown color ${name}`);
      return i;
    },
    get(index: number): PaletteEntry {
      const e = entries[index];
      if (!e) throw new Error(`palette: index ${index} out of range`);
      return e;
    },
  };
}

export const islandPalette: Palette = buildPalette(paletteSource as PaletteJson);
