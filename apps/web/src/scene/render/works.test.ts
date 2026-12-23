import { Box3, type Mesh, type MeshStandardMaterial, Vector3 } from "three";
import { afterEach, describe, expect, it, vi } from "vitest";
import { countExposedFaces, meshVoxels } from "../voxel/mesher.ts";
import { cellMeters, drawWork, kindOf, letter, pictureGrid, PIGMENTS, shapeGrid } from "./works.ts";

afterEach(() => vi.unstubAllGlobals());
const colour = (c: string) => PIGMENTS.index(c);
/** Letters of a plain width, like a typewriter's. */
const typed = (s: string) => s.length * 0.55;
const here = () => ({ x: 0, y: 1, z: 0.1 });

/** A canvas that only remembers what was written on it. */
function canvases() {
  const written: { text: string; font: string }[] = [];
  vi.stubGlobal("document", {
    createElement: () => {
      const g = {
        font: "", fillStyle: "", textAlign: "", textBaseline: "",
        fillRect() {},
        measureText: (s: string) => ({ width: typed(s) * Number(/(\d+)px/.exec(g.font)![1]) }),
        fillText(text: string) { written.push({ text, font: g.font }); },
      };
      return { width: 0, height: 0, getContext: () => g };
    },
  });
  return written;
}

describe("pigments", () => {
  it("has a colour for each of the contract's letters, and none twice", () => {
    const all = [..."kwsntroygdcbvp"].map((c) => PIGMENTS.get(colour(c)).hex);
    expect(new Set(all).size).toBe(14);
    expect(PIGMENTS.entries).toHaveLength(15);
  });
});

describe("a picture", () => {
  it("has its first row on top, and leaves the dots bare", () => {
    const g = pictureGrid(["rb.", "..y"]);
    expect([g.sx, g.sy, g.sz]).toEqual([3, 2, 1]);
    expect([g.get(0, 1, 0), g.get(1, 1, 0), g.get(2, 1, 0), g.get(0, 0, 0), g.get(2, 0, 0)]).toEqual([colour("r"), colour("b"), 0, 0, colour("y")]);
  });

  it("fits the cloth with square cells, and lies on it as thin as paint", () => {
    const size = (rows: string[]) => {
      const { group } = drawWork({ picture: rows }, here);
      group.updateMatrixWorld(true);
      return new Box3().setFromObject(group);
    };
    const wide = size(["b".repeat(24), "y".repeat(24)]).getSize(new Vector3());
    expect(wide.x).toBeCloseTo(14 / 16);
    expect(wide.y).toBeCloseTo((14 / 16) * (2 / 24));
    expect(wide.z).toBeCloseTo(0.012);
    const box = size(Array(24).fill("b".repeat(24)));
    expect(box.getCenter(new Vector3()).toArray().map((v) => +v.toFixed(3))).toEqual([0, 1, 0.106]);
    // One cell does not become a poster.
    expect(size(["r"]).getSize(new Vector3()).x).toBeCloseTo(0.125);
  });
});

describe("a carving", () => {
  it("stands on its first layer, with each layer's first row at the back", () => {
    const g = shapeGrid([["r.", "b."], [".y", ".."]]);
    expect([g.sx, g.sy, g.sz]).toEqual([2, 2, 2]);
    expect([g.get(0, 0, 0), g.get(0, 0, 1), g.get(1, 1, 0), g.get(1, 1, 1)]).toEqual([colour("r"), colour("b"), colour("y"), 0]);
  });

  it("draws only what can be seen of it", () => {
    const solid = Array.from({ length: 16 }, () => Array<string>(16).fill("s".repeat(16)));
    const grid = shapeGrid(solid);
    expect(countExposedFaces(grid)).toBe(6 * 256);
    // Six flat sides of one colour.
    expect(meshVoxels(grid, PIGMENTS, { voxelSize: 1, pivotVoxel: [0, 0, 0] }).triangleCount).toBe(12);
  });

  it("fits the plinth whatever it is, and stands on it", () => {
    for (const [layers, side] of [[Array(16).fill(["s".repeat(4)]), 0.85], [[Array(16).fill("s".repeat(16))], 0.85], [[["r"]], 0.17]] as [string[][], number][]) {
      const { group } = drawWork({ shape: layers }, here);
      group.updateMatrixWorld(true);
      const box = new Box3().setFromObject(group), size = box.getSize(new Vector3());
      expect(Math.max(size.x, size.y, size.z)).toBeCloseTo(side);
      expect(box.min.y).toBeCloseTo(1);
      expect((box.min.x + box.max.x) / 2).toBeCloseTo(0);
    }
    expect(cellMeters(shapeGrid([["ss"]]), 0.85, 1)).toBeCloseTo(0.425);
  });
});

describe("words", () => {
  const board = { width: 900, height: 620 };

  it("fits 1 to 280 characters on the board, in letters that can still be read", () => {
    const text = "I built this yard with my own paws. Here is the box for letters, there is the easel, and that lump of stone will be a boat one day. ".repeat(3);
    for (const n of [1, 2, 7, 30, 80, 150, 280]) {
      const words = text.slice(0, n).trim(), { size, lines } = letter(words, board, typed);
      expect(lines.join(" "), `${n}`).toBe(words);
      expect(lines.length * size * 1.2, `${n}`).toBeLessThanOrEqual(board.height);
      for (const l of lines) expect(typed(l) * size, `${n}`).toBeLessThanOrEqual(board.width);
      expect(size, `${n}`).toBeGreaterThanOrEqual(45);
    }
  });

  it("makes lines of about one length, and keeps the ones that were written", () => {
    expect(letter("Pip lives here. Knock, please.", board, typed).lines.length).toBeGreaterThan(1);
    expect(letter("Shop\nopen", board, typed).lines).toEqual(["Shop", "open"]);
    const { lines } = letter("one two three four five six seven eight nine ten eleven twelve", board, typed);
    const lengths = lines.map((l) => l.length);
    expect(Math.max(...lengths) - Math.min(...lengths)).toBeLessThan(8);
  });

  it("makes the letters smaller for one long word, and cuts a text without spaces anywhere", () => {
    expect(letter("Extraordinarily", board, typed).lines).toEqual(["Extraordinarily"]);
    const plain = "おはよう池さん今日はいい天気ですね".repeat(10), { size, lines } = letter(plain, board, (s) => s.length);
    expect(lines.join("")).toBe(plain);
    expect(size).toBeGreaterThan(45);
    // A letter of several code points stays whole.
    expect(letter("👩‍🌾".repeat(60), board, () => 1).lines.join(" ")).toMatch(/^(👩‍🌾| )+$/u);
  });

  it("cuts only a word that no line could hold, and runs a list of tiny lines together", () => {
    const howl = "a".repeat(280), cut = letter(howl, board, typed);
    expect(cut.lines.join("")).toBe(howl);
    expect(cut.size).toBeGreaterThan(45);
    const list = letter(Array(140).fill("x").join("\n"), board, typed);
    expect(list.size).toBeGreaterThan(40);
    expect(list.lines.join(" ").split(" ")).toHaveLength(140);
  });

  it("writes them as they are, whatever they look like", () => {
    const written = canvases();
    const evil = "<b onclick=alert(1)>hi</b>";
    drawWork({ words: evil }, here).dispose();
    expect(written.map((w) => w.text).join(" ")).toBe(evil);
  });
});

describe("a drawn work", () => {
  const meshes = (group: { traverse(f: (o: object) => void): void }) => {
    const out: Mesh[] = [];
    group.traverse((o) => (o as Mesh).isMesh && out.push(o as Mesh));
    return out;
  };

  it("gives back all that was made for it, and leaves the voxels' own material alone", () => {
    canvases();
    for (const work of [{ words: "Hello" }, { picture: ["rb"] }, { shape: [["r"]] }]) {
      const drawn = drawWork(work, here);
      const [mesh] = meshes(drawn.group);
      const material = mesh!.material as MeshStandardMaterial, freed: string[] = [];
      mesh!.geometry.addEventListener("dispose", () => freed.push("geometry"));
      material.addEventListener("dispose", () => freed.push("material"));
      material.map?.addEventListener("dispose", () => freed.push("texture"));
      drawn.dispose();
      expect(freed.sort(), kindOf(work)).toEqual("words" in work ? ["geometry", "material", "texture"] : ["geometry"]);
    }
  });

  it("goes only where its object has a place for it", () => {
    expect(meshes(drawWork({ picture: ["rb"] }, () => undefined).group)).toHaveLength(0);
    const { group } = drawWork({ picture: ["rb"], shape: [["r"]] }, (kind) => (kind === "shape" ? { x: 0, y: 2, z: 0 } : undefined));
    expect(meshes(group).map((m) => m.name)).toEqual(["shape"]);
    expect(meshes(group)[0]!.castShadow).toBe(true);
  });
});
