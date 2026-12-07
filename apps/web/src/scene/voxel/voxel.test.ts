import { describe, expect, it } from "vitest";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import type { GLTF } from "three/addons/loaders/GLTFLoader.js";
import { Mesh } from "three";
import { VoxelGrid } from "./grid.ts";
import { countExposedFaces, meshVoxels } from "./mesher.ts";
import { islandPalette as P } from "./palette.ts";
import { writeGlb } from "./glb.ts";

const VS = 1 / 16;
const opts = { voxelSize: VS, pivotVoxel: [0, 0, 0] as [number, number, number] };

function parseGlb(bytes: Uint8Array): Promise<GLTF> {
  const ab = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
  return new Promise((resolve, reject) => new GLTFLoader().parse(ab, "", resolve, reject));
}

describe("greedy mesher", () => {
  it("a single voxel is six quads", () => {
    const g = new VoxelGrid(1, 1, 1).box(0, 0, 0, 0, 0, 0, P.index("stone.mid"));
    const m = meshVoxels(g, P, opts);
    expect(m.triangleCount).toBe(12);
    expect(m.vertexCount).toBe(24);
  });

  it("merges coplanar faces of one colour and never emits internal faces", () => {
    const g = new VoxelGrid(8, 8, 8).box(0, 0, 0, 7, 7, 7, P.index("stone.mid"));
    expect(countExposedFaces(g)).toBe(6 * 64);
    const m = meshVoxels(g, P, opts);
    expect(m.triangleCount).toBe(12);
  });

  it("does not merge across colours", () => {
    const g = new VoxelGrid(2, 1, 1);
    g.set(0, 0, 0, P.index("stone.mid"));
    g.set(1, 0, 0, P.index("stone.dark"));
    const m = meshVoxels(g, P, opts);
    // 2 end caps + 4 sides × 2 colours.
    expect(m.triangleCount / 2).toBe(10);
  });

  it("bakes darker AO into an inside corner", () => {
    const c = P.index("stone.mid");
    // Floor plus a wall along +z: the floor voxels at the wall base get occluded corners.
    const g = new VoxelGrid(3, 2, 3).box(0, 0, 0, 2, 0, 2, c).box(0, 1, 2, 2, 1, 2, c);
    const m = meshVoxels(g, P, opts);
    let minUp = Infinity;
    let maxUp = 0;
    for (let i = 0; i < m.vertexCount; i++) {
      const y = m.positions[i * 3 + 1]!;
      if (Math.abs(y - VS) > 1e-9) continue; // top of the floor layer
      const r = m.colors[i * 3]!;
      minUp = Math.min(minUp, r);
      maxUp = Math.max(maxUp, r);
    }
    expect(minUp).toBeLessThan(maxUp * 0.9);
  });

  it("stays well below one quad per exposed face on an AO-heavy organic shape", () => {
    const g = new VoxelGrid(24, 24, 24).ellipsoid(12, 12, 12, 11, 9, 11, P.index("oak.mid"));
    const m = meshVoxels(g, P, opts);
    expect(m.triangleCount / 2).toBeLessThan(countExposedFaces(g) * 0.8);
  });
});

describe("GLB writer", () => {
  const build = () => {
    const g = new VoxelGrid(4, 6, 4).box(0, 0, 0, 3, 5, 3, P.index("bark.mid")).box(1, 5, 1, 2, 5, 2, P.index("lantern.glow"));
    const mesh = meshVoxels(g, P, { voxelSize: VS, pivotVoxel: [2, 0, 2] });
    return writeGlb({
      voxelSize: VS,
      generator: "symbios-test",
      nodes: [{ name: "root", children: [{ name: "part", translation: [0, 0.1, 0], mesh }] }],
      animations: [
        {
          name: "bob",
          channels: [{ node: "part", path: "translation", times: [0, 0.5, 1], values: [0, 0.1, 0, 0, 0.2, 0, 0, 0.1, 0] }],
        },
      ],
      extras: { assetId: "test.asset" },
    });
  };

  it("is deterministic", () => {
    expect(Buffer.from(build()).equals(Buffer.from(build()))).toBe(true);
  });

  it("round-trips through three's GLTFLoader with quantized attributes", async () => {
    const gltf = await parseGlb(build());
    const meshes: Mesh[] = [];
    gltf.scene.traverse((o) => {
      if (o instanceof Mesh) meshes.push(o);
    });
    expect(meshes).toHaveLength(1);
    const geo = meshes[0]!.geometry;
    expect(geo.getAttribute("position")).toBeDefined();
    expect(geo.getAttribute("color")).toBeDefined();
    expect(geo.getAttribute("_fx")).toBeDefined();
    expect(geo.getAttribute("normal")).toBeUndefined();
    geo.computeBoundingBox();
    // 4 voxels wide centred on the pivot, scaled by the geometry node.
    const bb = geo.boundingBox!.clone().applyMatrix4(meshes[0]!.matrix);
    expect(bb.max.x - bb.min.x).toBeCloseTo(4 * VS, 6);
    expect(bb.min.y).toBeCloseTo(0, 6);
    expect(bb.max.y).toBeCloseTo(6 * VS, 6);
    expect(gltf.animations.map((a) => a.name)).toEqual(["bob"]);
    expect(gltf.animations[0]!.duration).toBeCloseTo(1, 6);
  });
});
