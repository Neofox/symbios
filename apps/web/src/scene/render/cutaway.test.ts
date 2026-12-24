import { type Data3DTexture, Mesh, ShaderLib, Vector3, type Box3, type Material, type WebGLProgramParametersWithUniforms, type WebGLRenderer } from "three";
import { afterEach, describe, expect, it, vi } from "vitest";
import { compileLooks } from "../blocks/mesher.ts";
import { COTTAGE_AT, cottageFixture, editFixture } from "../blocks/test-fixture.ts";
import { Cutaway, openMaterial, OPENING_SECONDS, veiled } from "./cutaway.ts";
import type { Cells, Sight } from "./indoors.ts";
import { voxelMaterial } from "./materials.ts";
import { BlockTerrain } from "./terrain-lod.ts";

const f = cottageFixture(), { origin: O, blockMeters: B } = f.store.volume, looks = compileLooks(f.rules.materials);
const metres = (x: number, y: number, z: number) => new Vector3(O.x + (COTTAGE_AT.x + x) * B, O.y + (COTTAGE_AT.y + y) * B, O.z + (COTTAGE_AT.z + z) * B);
/** The creature in the middle of the cottage, seen from +x and +z. */
const sight: Sight = { feet: metres(4.5, 1, 5.5), eye: metres(16, 16, 18), fixtures: (cells: Cells) => (void cells, new Set<number>()) };
const FRAME = 1 / 60;

/** A cutaway of the cottage, and what it asked of the regions. */
function open() {
  const cut = vi.fn<(material?: Material, box?: Box3) => void>(), cutaway = new Cutaway();
  cutaway.ground(f.ground, f.rules.materials, looks);
  const play = (seconds: number, at: Sight | "nobody" = sight) => { for (let t = 0; t < seconds; t += FRAME) cutaway.update(at === "nobody" ? undefined : at, FRAME, { cut }); };
  return { cutaway, cut, play };
}
const uniforms = () => {
  const shader = compiled(openMaterial(false));
  return shader.uniforms as unknown as { uOpenCells: { value: Data3DTexture }; uOpenAt: { value: Vector3 } };
};
function compiled(material: Material): WebGLProgramParametersWithUniforms {
  const { vertexShader, fragmentShader } = ShaderLib.physical, shader = { uniforms: {}, vertexShader, fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
  material.onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
  return shader;
}
/** How open the shader finds the block around a place, 0 to 1. */
const mapped = (at: Vector3): number => {
  const { uOpenCells: { value: map }, uOpenAt: { value: from } } = uniforms(), { width, height } = map.image;
  const [x, y, z] = at.clone().sub(from).divideScalar(B).floor().toArray();
  return (map.image.data as Uint8Array)[x + width * (z + height * y)]! / 255;
};
const faces = (cutaway: Cutaway) => {
  const mesh = cutaway.group.children[0] as Mesh | undefined, position = mesh?.geometry.getAttribute("position");
  return Array.from({ length: (position?.count ?? 0) / 4 }, (_, i) => [0, 1, 2, 3].reduce((sum, k) => sum.add(new Vector3().fromBufferAttribute(position!, i * 4 + k)), new Vector3()).divideScalar(4));
};
const ROOF = metres(4.5, 13.5, 4.5), NEAR = metres(7.5, 2.5, 1.5), FAR = metres(0.5, 2.5, 1.5);

afterEach(() => vi.restoreAllMocks());

describe("opening a house", () => {
  it("takes less than half a second either way, block by block", () => {
    const { cutaway, play } = open();
    play(FRAME);
    expect(mapped(ROOF)).toBeGreaterThan(0);
    expect(mapped(ROOF)).toBeLessThan(0.1);
    play(OPENING_SECONDS / 2);
    expect(mapped(ROOF)).toBeCloseTo(0.5, 0);
    play(OPENING_SECONDS / 2 + 2 * FRAME);
    expect(OPENING_SECONDS).toBeLessThan(0.5);
    expect([ROOF, NEAR, FAR].map(mapped)).toEqual([1, 1, 0]);
    // A wall that comes back does so from where it is.
    const other: Sight = { ...sight, eye: metres(-7, 16, 18) };
    play(OPENING_SECONDS / 2, other);
    expect(mapped(NEAR)).toBeGreaterThan(0.2);
    expect(mapped(NEAR)).toBeLessThan(0.8);
    play(FRAME, sight);
    const turned = mapped(NEAR);
    play(0.1, sight);
    expect(mapped(NEAR)).toBeGreaterThan(turned);
    play(1, "nobody");
    expect(cutaway.active).toBe(false);
    expect([ROOF, NEAR, FAR].map(mapped)).toEqual([0, 0, 0]);
  });

  it("asks nothing of the picture while closed, and leaves nothing behind", () => {
    const { cutaway, cut, play } = open();
    const { value: map } = uniforms().uOpenCells, uploads = map.version;
    play(1, "nobody");
    play(1, { ...sight, feet: metres(-6, 0, 5) });
    expect(cut).not.toHaveBeenCalled();
    expect(cutaway.group.children).toEqual([]);
    expect(cutaway.places).toEqual([]);
    expect(map.version).toBe(uploads);
    play(1);
    expect(cut).toHaveBeenLastCalledWith(cutaway.materials[0], expect.anything());
    const used = map.version, gone = vi.fn();
    expect(used).toBeGreaterThan(uploads);
    // Open and at rest it uploads nothing, and draws one mesh more.
    play(1);
    expect(map.version).toBe(used);
    expect(cut).toHaveBeenCalledTimes(1);
    expect(cutaway.group.children).toHaveLength(1);
    (cutaway.group.children[0] as Mesh).geometry.addEventListener("dispose", gone);
    play(1, "nobody");
    expect(gone).toHaveBeenCalledTimes(1);
    expect(cutaway.group.children).toEqual([]);
    expect(cut.mock.lastCall).toEqual([]);
  });

  it("closes each block that is cut, in its own colour and nowhere else", () => {
    const { cutaway, play } = open();
    play(1);
    const all = faces(cutaway), on = (y: number) => all.filter((p) => Math.abs(p.y - metres(0, y, 0).y) < 1e-6);
    // The plinth under the two open walls and the post between them.
    expect(on(1)).toHaveLength(8 + 7);
    // The plate on the two far walls and their three posts.
    expect(on(9)).toHaveLength(10 + 7);
    // The ends of the far walls, a post of eight blocks each.
    expect(all).toHaveLength(15 + 17 + 2 * 8);
    const mesh = cutaway.group.children[0] as Mesh, color = mesh.geometry.getAttribute("color");
    const cobble = looks.toneLinear[looks.side[looks.materials.indexOf("cobble") * 2]! * 3]!;
    const plinth = all.findIndex((p) => Math.abs(p.y - metres(0, 1, 0).y) < 1e-6);
    expect(color.getX(plinth * 4) / cobble).toBeGreaterThan(0.7);
    expect(color.getX(plinth * 4) / cobble).toBeLessThan(1);
    // Each looks out of the block that stands, to where the other was.
    const index = mesh.geometry.index!, position = mesh.geometry.getAttribute("position"), [a, b, c] = [0, 1, 2].map((k) => new Vector3().fromBufferAttribute(position, index.getX(plinth * 6 + k)));
    expect(b!.sub(a!).cross(c!.sub(a!)).normalize().toArray()).toEqual([0, 1, 0]);
  });

  it("follows the blocks while it is open", () => {
    const { cutaway, cut, play } = open();
    play(1);
    const before = faces(cutaway).length;
    const post = { x: COTTAGE_AT.x, y: COTTAGE_AT.y + 8, z: COTTAGE_AT.z + 3 }, { ground } = editFixture(f, [{ pos: post, to: "air" }]);
    cutaway.ground(ground, f.rules.materials, looks);
    cutaway.update(sight, FRAME, { cut });
    expect(faces(cutaway)).toHaveLength(before - 1);
    expect(cut).toHaveBeenCalledTimes(2);
  });

  it("lets a click through what is not there, and nothing else", () => {
    const { cutaway, play } = open(), up = { x: 0, y: 1, z: 0 }, out = { x: 1, y: 0, z: 0 };
    const roof = metres(4.5, 14.99, 4.5).setY(metres(0, 15, 0).y), near = metres(8, 2.5, 1.5), floor = metres(4.5, 1, 4.5);
    expect(cutaway.seenThrough(roof, up)).toBe(false);
    play(1);
    expect([cutaway.seenThrough(roof, up), cutaway.seenThrough(near, out)]).toEqual([true, true]);
    expect([cutaway.seenThrough(floor, up), cutaway.seenThrough(metres(1, 2.5, 1.5), out)]).toEqual([false, false]);
  });

  it("keeps the rain off the roof that is gone and out of the view of the room", () => {
    const { cutaway: { shelter }, play } = open(), lands = metres(4.5, 15, 4.5), front = metres(10, 9, 11), beside = metres(-3, 3, 5);
    const at = (p: Vector3) => [p.x, p.y, p.z] as const;
    expect([shelter.covers(...at(lands)), shelter.hides(...at(front))]).toEqual([false, false]);
    play(1);
    expect([shelter.covers(...at(lands)), shelter.hides(...at(front))]).toEqual([true, true]);
    expect([shelter.covers(...at(metres(-3, 0, 5))), shelter.hides(...at(beside))]).toEqual([false, false]);
  });
});

describe("what it is drawn with", () => {
  it("fits into three's shader", () => {
    const blocks = compiled(openMaterial(false)), cut = compiled(openMaterial(true));
    for (const { vertexShader, fragmentShader } of [blocks, cut]) {
      expect(vertexShader).toContain("centroid varying vec3 vOpenAt;");
      expect(fragmentShader).toContain("texelFetch(uOpenCells");
    }
    expect(openMaterial(false).customProgramCacheKey()).not.toBe(openMaterial(true).customProgramCacheKey());
    expect(openMaterial(false).customProgramCacheKey()).not.toBe(voxelMaterial({ fx: false }).customProgramCacheKey());
    const left = { value: 0.5 }, door = compiled(veiled(voxelMaterial({ fx: true }), left));
    expect(door.uniforms.uLeft).toBe(left);
    expect(door.fragmentShader).toContain("uLeft");
  });

  it("is used only for the regions that it touches, whatever is built meanwhile", () => {
    const usual = voxelMaterial({ fx: false }), other = openMaterial(false), terrain = new BlockTerrain(looks, usual);
    terrain.publish({ kind: "baseline", store: f.store, previous: undefined, changedChunks: [], changedBodies: [], changedCells: undefined, cellBodies: undefined, changedScenery: [] });
    terrain.process();
    const drawn = () => new Set(terrain.group.children.map((mesh) => (mesh as Mesh).material));
    const box = (terrain.group.children[0] as Mesh).geometry.boundingBox!;
    expect(drawn()).toEqual(new Set([usual]));
    terrain.cut(other, box);
    expect(drawn()).toEqual(new Set([other]));
    const { pub } = editFixture(f, [{ pos: { x: 2, y: 3, z: 2 }, to: "air" }]);
    terrain.publish(pub);
    terrain.process();
    expect(drawn()).toEqual(new Set([other]));
    terrain.cut(other, box.clone().translate(new Vector3(500, 0, 0)));
    expect(drawn()).toEqual(new Set([usual]));
    terrain.cut();
    expect(drawn()).toEqual(new Set([usual]));
    terrain.dispose();
  });
});
