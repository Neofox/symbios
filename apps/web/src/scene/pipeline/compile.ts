import type { AssetDefinition } from "@symbios/contracts";
import type { AssetSource, BuildContext, ClipDef, PartDef } from "../voxel/asset.ts";
import { type GlbAnimation, type GlbNode, writeGlb } from "../voxel/glb.ts";
import { VoxelGrid, hash3, rng, valueNoise2 } from "../voxel/grid.ts";
import { meshVoxels } from "../voxel/mesher.ts";
import type { Palette } from "../voxel/palette.ts";

export const VOXEL_SIZE = 1 / 16;
export const LICENSE = "LicenseRef-Symbios-Original";

export interface CompiledAsset {
  definition: AssetDefinition;
  glb: Uint8Array;
  stats: { parts: number; triangles: number; vertices: number; voxels: number };
}

export function buildContext(palette: Palette): BuildContext {
  return {
    palette,
    c: (name) => palette.index(name),
    grid: (sx, sy, sz) => new VoxelGrid(sx, sy, sz),
    rng,
    hash3,
    noise2: valueNoise2,
    ramp(names, seed, scale = 2) {
      const idx = names.map((n) => palette.index(n));
      return (x, y, z) => idx[Math.floor(hash3(Math.floor(x / scale), Math.floor(y / scale), Math.floor(z / scale), seed) * idx.length)]!;
    },
  };
}

function eulerDegToQuat([xd, yd, zd]: [number, number, number]): [number, number, number, number] {
  const r = Math.PI / 360;
  const c1 = Math.cos(xd * r);
  const c2 = Math.cos(yd * r);
  const c3 = Math.cos(zd * r);
  const s1 = Math.sin(xd * r);
  const s2 = Math.sin(yd * r);
  const s3 = Math.sin(zd * r);
  return [s1 * c2 * c3 + c1 * s2 * s3, c1 * s2 * c3 - s1 * c2 * s3, c1 * c2 * s3 + s1 * s2 * c3, c1 * c2 * c3 - s1 * s2 * s3];
}

interface Flat {
  part: PartDef;
  joint: [number, number, number];
}

function flatten(parts: PartDef[], parent: [number, number, number], out: Flat[]): void {
  for (const p of parts) {
    const at = p.at ?? [0, 0, 0];
    const joint: [number, number, number] = [parent[0] + at[0], parent[1] + at[1], parent[2] + at[2]];
    out.push({ part: p, joint });
    flatten(p.children ?? [], joint, out);
  }
}

/**
 * Compiles one source into a deterministic GLB and its AssetManifest entry.
 * `sourcePath` and `runtimePath` are repo-relative (assets/source/..., assets/runtime/...).
 */
export function compileAsset(src: AssetSource, palette: Palette, sourcePath: string, runtimePath: string, voxelMeters = VOXEL_SIZE): CompiledAsset {
  const ctx = buildContext(palette);
  const built = src.build(ctx);
  const vs = voxelMeters;
  const flat: Flat[] = [];
  flatten(built.parts, [0, 0, 0], flat);

  const names = new Set<string>();
  for (const f of flat) {
    if (!/^[a-z][a-z0-9_]{0,39}$/.test(f.part.name)) throw new Error(`${src.assetId}: bad part name ${f.part.name}`);
    if (names.has(f.part.name)) throw new Error(`${src.assetId}: duplicate part ${f.part.name}`);
    names.add(f.part.name);
  }

  // Rest-pose voxel bounds in pivot space.
  const min = [Infinity, Infinity, Infinity];
  const max = [-Infinity, -Infinity, -Infinity];
  let voxels = 0;
  for (const { part, joint } of flat) {
    const b = part.grid?.bounds();
    if (!b || !part.grid) continue;
    voxels += part.grid.count();
    const o = part.origin ?? [0, 0, 0];
    for (let c = 0; c < 3; c++) {
      min[c] = Math.min(min[c]!, joint[c]! + b.min[c]! - o[c]!);
      max[c] = Math.max(max[c]!, joint[c]! + b.max[c]! + 1 - o[c]!);
    }
  }
  if (!Number.isFinite(min[0])) throw new Error(`${src.assetId}: no voxels`);

  let triangles = 0;
  let vertices = 0;
  const lods = src.lods ?? (src.category === "flora" || src.category === "prop" ? [2, 4] : []);
  const toNode = (p: PartDef): GlbNode => {
    const node: GlbNode = { name: p.name };
    const at = p.at ?? [0, 0, 0];
    if (at[0] || at[1] || at[2]) node.translation = [at[0] * vs, at[1] * vs, at[2] * vs];
    if (p.grid) {
      const o = p.origin ?? [0, 0, 0];
      const meshOpts = p.sway
        ? { voxelSize: vs, pivotVoxel: o, swayFromY: p.sway.fromY, swayRamp: p.sway.ramp }
        : { voxelSize: vs, pivotVoxel: o };
      const mesh = meshVoxels(p.grid, palette, meshOpts);
      triangles += mesh.triangleCount;
      vertices += mesh.vertexCount;
      node.mesh = mesh;
      for (const f of lods) {
        const lodOpts = { voxelSize: vs * f, pivotVoxel: [o[0] / f, o[1] / f, o[2] / f] as [number, number, number] };
        const lodMesh = meshVoxels(downsample(p.grid, f), palette, p.sway ? { ...lodOpts, swayFromY: p.sway.fromY / f, swayRamp: p.sway.ramp / f } : lodOpts);
        if (lodMesh.triangleCount) (node.children ??= []).push({ name: `${p.name}__lod${f}`, mesh: lodMesh, extras: { symbios: { lod: f } } });
      }
    }
    if (p.hints) node.extras = { symbios: p.hints };
    if (p.children?.length) (node.children ??= []).push(...p.children.map(toNode));
    return node;
  };
  const nodes = built.parts.map(toNode);

  const restT = new Map<string, [number, number, number]>();
  for (const f of flat) {
    const at = f.part.at ?? [0, 0, 0];
    restT.set(f.part.name, [at[0] * vs, at[1] * vs, at[2] * vs]);
  }
  const animations: GlbAnimation[] = (built.clips ?? []).map((clip) => bakeClip(clip, restT, src.assetId, voxelMeters));

  const glb = writeGlb({
    voxelSize: vs,
    generator: "symbios-voxel-pipeline/1",
    nodes,
    animations,
    extras: { symbios: { assetId: src.assetId, version: src.version, paletteId: palette.id, voxelSizeMeters: vs } },
  });

  const r = (v: number) => Math.round(v * vs * 1e6) / 1e6;
  const definition: AssetDefinition = {
    assetId: src.assetId,
    version: src.version,
    category: src.category,
    source: { path: sourcePath, format: "procedural" },
    runtime: { path: runtimePath, sizeBytes: glb.byteLength, triangles },
    dimensionsVoxels: { x: max[0]! - min[0]!, y: max[1]! - min[1]!, z: max[2]! - min[2]! },
    boundsMeters: { min: { x: r(min[0]!), y: r(min[1]!), z: r(min[2]!) }, max: { x: r(max[0]!), y: r(max[1]!), z: r(max[2]!) } },
    footprint: src.footprint,
    blocksNavigation: src.blocksNavigation,
    animationClips: (built.clips ?? []).map((c) => ({ name: c.name, loop: c.loop, durationMillis: c.durationMillis })),
    attachmentPoints: (built.attachments ?? []).map((a) => ({
      name: a.name,
      position: { x: r(a.at[0]), y: r(a.at[1]), z: r(a.at[2]) },
      yaw: a.yaw,
    })),
    provenance: {
      author: src.provenance.author,
      tool: src.provenance.tool,
      license: LICENSE,
      ...(src.provenance.notes ? { notes: src.provenance.notes } : {}),
    },
  };
  return { definition, glb, stats: { parts: flat.length, triangles, vertices, voxels } };
}

/**
 * Level-of-detail grid: each f×f×f block becomes one voxel of its most common
 * colour when enough of it is filled (thin trunks and stems survive at f = 2).
 */
export function downsample(g: VoxelGrid, f: number): VoxelGrid {
  const out = new VoxelGrid(Math.ceil(g.sx / f), Math.ceil(g.sy / f), Math.ceil(g.sz / f));
  const need = Math.max(1, Math.floor(f * f * f * 0.18));
  const counts = new Map<number, number>();
  for (let Z = 0; Z < out.sz; Z++)
    for (let Y = 0; Y < out.sy; Y++)
      for (let X = 0; X < out.sx; X++) {
        counts.clear();
        let filled = 0;
        for (let z = Z * f; z < Math.min(g.sz, Z * f + f); z++)
          for (let y = Y * f; y < Math.min(g.sy, Y * f + f); y++)
            for (let x = X * f; x < Math.min(g.sx, X * f + f); x++) {
              const c = g.get(x, y, z);
              if (!c) continue;
              filled++;
              counts.set(c, (counts.get(c) ?? 0) + 1);
            }
        if (filled < need) continue;
        let best = 0;
        let bestN = -1;
        for (const [c, n] of counts) if (n > bestN || (n === bestN && c < best)) [best, bestN] = [c, n];
        out.set(X, Y, Z, best);
      }
  return out;
}

function bakeClip(clip: ClipDef, restT: Map<string, [number, number, number]>, assetId: string, voxelMeters: number): GlbAnimation {
  const dur = clip.durationMillis / 1000;
  return {
    name: clip.name,
    channels: clip.tracks.map((tr) => {
      const rest = restT.get(tr.part);
      if (!rest) throw new Error(`${assetId}/${clip.name}: unknown part ${tr.part}`);
      const keys = [...tr.keys].sort((a, b) => a.t - b.t);
      if (keys.length === 0) throw new Error(`${assetId}/${clip.name}: empty track`);
      if (clip.loop && keys[keys.length - 1]!.t < 1) keys.push({ t: 1, v: keys[0]!.v });
      if (keys[0]!.t > 0) keys.unshift({ t: 0, v: keys[0]!.v });
      const times = keys.map((k) => k.t * dur);
      const values: number[] = [];
      for (const k of keys) {
        if (tr.path === "rotation") values.push(...eulerDegToQuat(k.v));
        else values.push(rest[0] + k.v[0] * voxelMeters, rest[1] + k.v[1] * voxelMeters, rest[2] + k.v[2] * voxelMeters);
      }
      return { node: tr.part, path: tr.path, times, values };
    }),
  };
}
