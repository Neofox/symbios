import { readFile } from "node:fs/promises";
import type { StaticProp } from "@symbios/contracts";
import { type BufferGeometry, InstancedMesh, Material, type Object3D, PerspectiveCamera, Raycaster, Vector3 } from "three";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { BlockStore } from "../blocks/store.ts";
import { Authority, tinyRules, tinyWorld } from "../blocks/test-authority.ts";
import { AssetLibrary } from "./assets.ts";
import { buildProps, pickScenery } from "./props.ts";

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

/** Two instanced trees and, with no runtime export, a placeholder clone; the camera sees all three. */
const field = (cleared: readonly string[] = []): StaticProp[] =>
  [
    { id: "scn_000001", x: 0, z: 5, assetId: "flora.tree.round" },
    { id: "scn_000002", x: 6, z: 5, assetId: "flora.tree.round" },
    { id: "scn_000003", x: 0, z: -5, assetId: "prop.no_such_asset" },
  ].map((p) => ({ ...p, y: 0, rotation: 0, ...(cleared.includes(p.id) ? { cleared: true } : {}) }));

function camera(): PerspectiveCamera {
  const cam = new PerspectiveCamera(65, 1.5, 0.1, 200);
  cam.position.set(0, 25, 30);
  cam.lookAt(0, 0, 0);
  return cam;
}

const clones = (props: { group: { children: Object3D[] } }) => props.group.children.filter((o) => !(o instanceof InstancedMesh));

describe("cleared scenery is hidden by ID", () => {
  it("picks the nearest visible instance or lit clone across fields, behind neither a roof nor a closer entity", async () => {
    const trunk = await buildProps(field().slice(0, 1), lib);
    const lamp = await buildProps([{ id: "scn_000002", x: 0, z: 7, y: 0, rotation: 0, assetId: "prop.lantern_post" }], lib);
    for (const f of [trunk, lamp]) {
      f.update(camera(), 900);
      f.group.updateMatrixWorld();
    }
    expect(clones(lamp)).toHaveLength(1);
    const ray = new Raycaster(new Vector3(0, 0.48, 10), new Vector3(0, 0, -1));
    const fields = [trunk.group, lamp.group];
    expect(pickScenery(ray, fields, 1)).toBeUndefined();
    expect(pickScenery(ray, fields)).toBe("scn_000002");
    lamp.hide(["scn_000002"]);
    expect(pickScenery(ray, fields)).toBe("scn_000001");
    trunk.hide(["scn_000001"]);
    trunk.update(camera(), 900);
    expect(pickScenery(ray, fields)).toBeUndefined();
    lamp.dispose();
    trunk.dispose();
  });

  it("hide(ids) hides an instanced and a cloned prop by scenery id", async () => {
    const props = await buildProps(field(), lib);
    const cam = camera();
    props.update(cam, 900);
    expect(props.stats()).toMatchObject({ instances: 3, visible: 2, hidden: 0 });
    const [clone] = clones(props);
    expect(clone?.visible).toBe(true);

    props.hide(["scn_000001", "scn_000003"]);
    expect(props.stats().hidden).toBe(2);
    // The camera has not moved: hiding alone must force the next update to re-cull.
    props.update(cam, 900);
    expect(props.stats()).toMatchObject({ instances: 3, visible: 1, hidden: 2 });
    expect(clone?.visible).toBe(false);

    // Idempotent; an ID the field does not hold (another world's) is ignored, never counted.
    props.hide(["scn_000001", "scn_000003", "scn_000099"]);
    props.update(cam, 900);
    expect(props.stats()).toMatchObject({ visible: 1, hidden: 2 });
    props.dispose();
  });

  it("props cleared in the download are built hidden", async () => {
    const props = await buildProps(field(["scn_000002", "scn_000003"]), lib);
    expect(props.stats().hidden).toBe(2);
    expect(clones(props)[0]?.visible).toBe(false);
    props.update(camera(), 900);
    expect(props.stats()).toMatchObject({ instances: 3, visible: 1, hidden: 2 });
    props.dispose();
  });

  it("a reload rebuilds every cleared prop hidden, not only the ones it flipped", async () => {
    // The previous store already had scn_000001 cleared; the reload's download also clears scn_000003.
    const world = (cleared: readonly string[]) => new Authority({ ...tinyWorld(), props: field(cleared) }).download();
    const previous = BlockStore.fromFull(world(["scn_000001"]), tinyRules());
    const store = BlockStore.fromFull(world(["scn_000001", "scn_000003"]), tinyRules());
    // What the sync lists for that reload: the flip only.
    expect(previous.changedScenery(store)).toEqual(["scn_000003"]);
    // The scene rebuilds the field from the reload's store (IslandScene #buildStatic).
    const props = await buildProps(store.props, lib);
    expect(props.stats().hidden).toBe(store.clearedScenery().length);
    props.update(camera(), 900);
    expect(props.stats()).toMatchObject({ visible: 1, hidden: 2 });
    expect(clones(props)[0]?.visible).toBe(false);
    props.dispose();
  });
});
