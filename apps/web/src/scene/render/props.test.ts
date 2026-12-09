import { readFile } from "node:fs/promises";
import { type BufferGeometry, InstancedMesh, Material } from "three";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { AssetLibrary } from "./assets.ts";
import { buildProps } from "./props.ts";

const base = "https://fixture.invalid/";
const lib = new AssetLibrary(base);
beforeAll(async () => {
  vi.stubGlobal("ProgressEvent", Event); // GLTFLoader reports fetch progress through this browser event.
  vi.stubGlobal("fetch", async (request: Request | string) => {
    const path = (typeof request === "string" ? request : request.url).slice(base.length);
    const bytes = await readFile(new URL("../../../../../assets/runtime/" + path, import.meta.url));
    return new Response(new Uint8Array(bytes));
  });
  await lib.loadManifest();
});
afterAll(() => vi.unstubAllGlobals());

describe("prop field disposal", () => {
  it("frees the field's canopy geometries and faded materials, never the asset templates", async () => {
    const placements = [[0, 5], [6, 5], [0, -5]].map(([x, z], i) => ({ id: `scn_00000${i + 1}`, x: x!, z: z!, y: 0, rotation: 0, assetId: "flora.tree.round" }));
    const clone = vi.spyOn(Material.prototype, "clone");
    const props = await buildProps(placements, lib);
    const faded = clone.mock.results.map((r) => r.value as Material).filter((m) => m.customProgramCacheKey().endsWith("_canopy_instance"));
    clone.mockRestore();
    const meshes = props.group.children.filter((m): m is InstancedMesh => m instanceof InstancedMesh);
    const canopies = meshes.filter((m) => m.geometry.getAttribute("canopyCoverage") !== undefined);
    expect(canopies.length).toBeGreaterThan(0);
    expect(faded).toHaveLength(canopies.length);

    const disposed = new Set<unknown>();
    // What WebGLGeometries frees on dispose: every attribute and the index the geometry holds then.
    const freed: string[][] = [];
    const watch = (o: BufferGeometry | Material) => o.addEventListener("dispose", () => disposed.add(o));
    for (const m of canopies)
      m.geometry.addEventListener("dispose", (e) => freed.push([...Object.keys(e.target.attributes), ...(e.target.index ? ["index"] : [])]));
    const templates = meshes.filter((m) => !canopies.includes(m));
    for (const m of meshes) {
      watch(m.geometry);
      watch(m.material as Material);
    }
    for (const m of faded) watch(m);

    props.dispose();

    for (const m of canopies) expect(disposed.has(m.geometry)).toBe(true);
    for (const m of faded) expect(disposed.has(m)).toBe(true);
    expect(freed).toEqual(canopies.map(() => ["canopyCoverage"]));
    for (const m of templates) expect(disposed.has(m.geometry)).toBe(false);
    for (const m of meshes) if (!faded.includes(m.material as Material)) expect(disposed.has(m.material)).toBe(false);
  });
});
