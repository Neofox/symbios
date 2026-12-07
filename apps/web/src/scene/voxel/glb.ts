import type { MeshData } from "./mesher.ts";

/**
 * Minimal, dependency-free, deterministic glTF 2.0 binary writer for voxel
 * meshes. Same input gives byte-identical output (stable key order, no
 * timestamps), so the asset pipeline can check exports for drift.
 *
 * Vertex layout (KHR_mesh_quantization):
 * - POSITION  SHORT VEC3, in half-voxel units; the mesh node scales by voxelSize/2
 * - COLOR_0   UNSIGNED_SHORT normalized VEC3 (linear RGB, AO baked)
 * - _FX       UNSIGNED_BYTE normalized VEC2 (sway weight, emissive)
 * - no NORMAL: glTF clients must then compute flat normals, which is exactly
 *   right for voxels and saves 12 bytes per vertex.
 * Every attribute element is padded to 4-byte boundaries (byteStride).
 */

export interface GlbNode {
  name: string;
  translation?: [number, number, number];
  rotation?: [number, number, number, number];
  scale?: [number, number, number];
  mesh?: MeshData;
  extras?: Record<string, unknown>;
  children?: GlbNode[];
}

export interface GlbChannel {
  node: string;
  path: "translation" | "rotation" | "scale";
  /** Keyframe times in seconds, ascending. */
  times: number[];
  /** Flattened values (3 per key for translation/scale, 4 for rotation). */
  values: number[];
}

export interface GlbAnimation {
  name: string;
  channels: GlbChannel[];
}

export interface GlbDocument {
  nodes: GlbNode[];
  animations?: GlbAnimation[];
  voxelSize: number;
  extras?: Record<string, unknown>;
  generator: string;
}

const FLOAT = 5126;
const SHORT = 5122;
const UNSIGNED_BYTE = 5121;
const UNSIGNED_SHORT = 5123;
const UNSIGNED_INT = 5125;
const ARRAY_BUFFER = 34962;
const ELEMENT_ARRAY_BUFFER = 34963;

interface Json {
  [k: string]: unknown;
}

export function writeGlb(doc: GlbDocument): Uint8Array {
  const chunks: Uint8Array[] = [];
  let byteLength = 0;
  const bufferViews: Json[] = [];
  const accessors: Json[] = [];
  const meshes: Json[] = [];
  const nodes: Json[] = [];
  const nodeIndex = new Map<string, number>();
  const halfVoxel = doc.voxelSize / 2;

  function addView(bytes: Uint8Array, target: number | undefined, byteStride?: number): number {
    const pad = (4 - (byteLength % 4)) % 4;
    if (pad) {
      chunks.push(new Uint8Array(pad));
      byteLength += pad;
    }
    const view: Json = { buffer: 0, byteOffset: byteLength, byteLength: bytes.byteLength };
    if (byteStride !== undefined) view.byteStride = byteStride;
    if (target !== undefined) view.target = target;
    bufferViews.push(view);
    chunks.push(bytes);
    byteLength += bytes.byteLength;
    return bufferViews.length - 1;
  }

  function addAccessor(a: Json): number {
    accessors.push(a);
    return accessors.length - 1;
  }

  function encodeMesh(m: MeshData): number {
    const n = m.vertexCount;
    // POSITION: int16 half-voxels, stride 8.
    const posBuf = new ArrayBuffer(n * 8);
    const posView = new DataView(posBuf);
    const min = [Infinity, Infinity, Infinity];
    const max = [-Infinity, -Infinity, -Infinity];
    for (let i = 0; i < n; i++)
      for (let c = 0; c < 3; c++) {
        const q = Math.round(m.positions[i * 3 + c]! / halfVoxel);
        if (q < -32768 || q > 32767) throw new Error("glb: position out of int16 range");
        posView.setInt16(i * 8 + c * 2, q, true);
        min[c] = Math.min(min[c]!, q);
        max[c] = Math.max(max[c]!, q);
      }
    const pos = addAccessor({
      bufferView: addView(new Uint8Array(posBuf), ARRAY_BUFFER, 8),
      componentType: SHORT,
      count: n,
      type: "VEC3",
      min,
      max,
    });
    // COLOR_0: uint16 normalized, stride 8.
    const colBuf = new ArrayBuffer(n * 8);
    const colView = new DataView(colBuf);
    for (let i = 0; i < n; i++)
      for (let c = 0; c < 3; c++) {
        const v = Math.max(0, Math.min(1, m.colors[i * 3 + c]!));
        colView.setUint16(i * 8 + c * 2, Math.round(v * 65535), true);
      }
    const col = addAccessor({
      bufferView: addView(new Uint8Array(colBuf), ARRAY_BUFFER, 8),
      componentType: UNSIGNED_SHORT,
      normalized: true,
      count: n,
      type: "VEC3",
    });
    // _FX: uint8 normalized, stride 4.
    const fxBuf = new Uint8Array(n * 4);
    for (let i = 0; i < n; i++) {
      fxBuf[i * 4] = Math.round(Math.max(0, Math.min(1, m.fx[i * 2]!)) * 255);
      fxBuf[i * 4 + 1] = Math.round(Math.max(0, Math.min(1, m.fx[i * 2 + 1]!)) * 255);
    }
    const fx = addAccessor({
      bufferView: addView(fxBuf, ARRAY_BUFFER, 4),
      componentType: UNSIGNED_BYTE,
      normalized: true,
      count: n,
      type: "VEC2",
    });
    const big = n > 65535;
    const idxBytes = big ? new Uint8Array(new Uint32Array(m.indices).buffer) : new Uint8Array(Uint16Array.from(m.indices).buffer);
    const ind = addAccessor({
      bufferView: addView(idxBytes, ELEMENT_ARRAY_BUFFER),
      componentType: big ? UNSIGNED_INT : UNSIGNED_SHORT,
      count: m.indices.length,
      type: "SCALAR",
    });
    meshes.push({
      primitives: [{ attributes: { POSITION: pos, COLOR_0: col, _FX: fx }, indices: ind, material: 0, mode: 4 }],
    });
    return meshes.length - 1;
  }

  function addNode(n: GlbNode): number {
    const json: Json = { name: n.name };
    if (n.translation) json.translation = n.translation.map(round6);
    if (n.rotation) json.rotation = n.rotation.map(round6);
    if (n.scale) json.scale = n.scale.map(round6);
    if (n.extras) json.extras = n.extras;
    const index = nodes.length;
    nodes.push(json);
    if (nodeIndex.has(n.name)) throw new Error(`glb: duplicate node name ${n.name}`);
    nodeIndex.set(n.name, index);
    const children: number[] = [];
    if (n.mesh && n.mesh.vertexCount > 0) {
      // The quantized geometry lives in its own child so that the part node's
      // TRS stays in metres and animates cleanly.
      const geo = nodes.length;
      nodes.push({ name: `${n.name}__geo`, mesh: encodeMesh(n.mesh), scale: [halfVoxel, halfVoxel, halfVoxel].map(round6) });
      children.push(geo);
    }
    for (const c of n.children ?? []) children.push(addNode(c));
    if (children.length) json.children = children;
    return index;
  }

  const roots = doc.nodes.map(addNode);

  const animations: Json[] = [];
  for (const a of doc.animations ?? []) {
    const samplers: Json[] = [];
    const channels: Json[] = [];
    for (const ch of a.channels) {
      const node = nodeIndex.get(ch.node);
      if (node === undefined) throw new Error(`glb: animation ${a.name} targets unknown node ${ch.node}`);
      const width = ch.path === "rotation" ? 4 : 3;
      if (ch.values.length !== ch.times.length * width) throw new Error(`glb: ${a.name}/${ch.node}/${ch.path} value count mismatch`);
      const input = addAccessor({
        bufferView: addView(new Uint8Array(new Float32Array(ch.times).buffer), undefined),
        componentType: FLOAT,
        count: ch.times.length,
        type: "SCALAR",
        min: [Math.fround(ch.times[0]!)],
        max: [Math.fround(ch.times[ch.times.length - 1]!)],
      });
      const output = addAccessor({
        bufferView: addView(new Uint8Array(new Float32Array(ch.values).buffer), undefined),
        componentType: FLOAT,
        count: ch.times.length,
        type: width === 4 ? "VEC4" : "VEC3",
      });
      samplers.push({ input, output, interpolation: "LINEAR" });
      channels.push({ sampler: samplers.length - 1, target: { node, path: ch.path } });
    }
    animations.push({ name: a.name, samplers, channels });
  }

  const json: Json = {
    asset: { version: "2.0", generator: doc.generator },
    extensionsUsed: ["KHR_mesh_quantization"],
    extensionsRequired: ["KHR_mesh_quantization"],
    scene: 0,
    scenes: [doc.extras ? { nodes: roots, extras: doc.extras } : { nodes: roots }],
    nodes,
    materials: [
      {
        name: "voxel_matte",
        pbrMetallicRoughness: { baseColorFactor: [1, 1, 1, 1], metallicFactor: 0, roughnessFactor: 1 },
      },
    ],
    meshes,
    accessors,
    bufferViews,
    buffers: [{ byteLength: 0 }],
  };
  if (animations.length) json.animations = animations;

  const tailPad = (4 - (byteLength % 4)) % 4;
  if (tailPad) {
    chunks.push(new Uint8Array(tailPad));
    byteLength += tailPad;
  }
  (json.buffers as Json[])[0]!.byteLength = byteLength;

  const jsonBytes = new TextEncoder().encode(JSON.stringify(json));
  const jsonPad = (4 - (jsonBytes.byteLength % 4)) % 4;
  const jsonChunkLen = jsonBytes.byteLength + jsonPad;
  const total = 12 + 8 + jsonChunkLen + 8 + byteLength;
  const out = new Uint8Array(total);
  const dv = new DataView(out.buffer);
  dv.setUint32(0, 0x46546c67, true); // "glTF"
  dv.setUint32(4, 2, true);
  dv.setUint32(8, total, true);
  dv.setUint32(12, jsonChunkLen, true);
  dv.setUint32(16, 0x4e4f534a, true); // "JSON"
  out.set(jsonBytes, 20);
  out.fill(0x20, 20 + jsonBytes.byteLength, 20 + jsonChunkLen);
  let o = 20 + jsonChunkLen;
  dv.setUint32(o, byteLength, true);
  dv.setUint32(o + 4, 0x004e4942, true); // "BIN\0"
  o += 8;
  for (const c of chunks) {
    out.set(c, o);
    o += c.byteLength;
  }
  return out;
}

function round6(v: number): number {
  return Math.round(v * 1e6) / 1e6;
}
