/// <reference types="vite/client" />
import manifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
// Asset preview: compiles voxel sources live (assets/source/**/*.asset.ts) and
// renders them on a 1 m grid next to the creature for scale, from two 3/4
// views (front-right and back-left). No build step and no manifest change, so
// authors iterate on a source and look at it immediately.
//
//   /src/scene/dev/preview.html?assets=prop.standing_stone,prop.boulder_small
//     &lod=1|2|4|all   level of detail to show (all: one row per level)
//     &time=0.42       time of day (0.25 sunrise, 0.5 noon, 0.75 sunset, 0.95 night)
//     &scale=0         hide the creature
//     &zoom=3          how many times nearer the camera stands, for small things
//     &station=working how a station looks (idle, working or ready); without it all three are drawn at once
//     &clips=walk:0.25,graze   each asset once per clip, held at that part of it (default its start)
//
// tools/preview-asset.ts screenshots this page from the command line.
import {
  AmbientLight,
  type AnimationClip,
  AnimationMixer,
  BufferGeometry,
  Box3,
  BoxGeometry,
  Color,
  DirectionalLight,
  GridHelper,
  Group,
  HemisphereLight,
  LineBasicMaterial,
  LineLoop,
  type Mesh,
  MeshStandardMaterial,
  LinearToneMapping,
  type Object3D,
  PCFShadowMap,
  PerspectiveCamera,
  Mesh as ThreeMesh,
  Scene,
  SRGBColorSpace,
  Vector3,
  WebGLRenderer,
  Float32BufferAttribute,
} from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { compileAsset } from "../pipeline/compile.ts";
import { lightingFor } from "../render/daylight.ts";
import { drawAsVoxels } from "../render/assets.ts";
import { sceneUniforms } from "../render/materials.ts";
import type { AssetSource } from "../voxel/asset.ts";
import { islandPalette } from "../voxel/palette.ts";

export interface PreviewInfo {
  assetId: string;
  dimensionsVoxels: { x: number; y: number; z: number };
  sizeMeters: { x: number; y: number; z: number };
  footprint: { width: number; depth: number };
  voxels: number;
  triangles: Record<number, number>;
  glbBytes: number;
}

declare global {
  interface Window {
    previewReady?: boolean;
    previewError?: string;
    previewInfo?: PreviewInfo[];
  }
}

const sources = import.meta.glob<{ default: AssetSource }>("../../../../../assets/source/**/*.asset.ts");
const params = new URLSearchParams(location.search);
const ids = (params.get("assets") ?? params.get("asset") ?? "prop.signpost").split(",").filter(Boolean);
const files = (params.get("files") ?? "").split(",").filter(Boolean);
const lodParam = params.get("lod") ?? "1";
const levels = lodParam === "all" ? [1, 2, 4] : [Number(lodParam)];
const time = Number(params.get("time") ?? "0.42");
const showScale = params.get("scale") !== "0";
const station = params.get("station");
const zoom = Number(params.get("zoom") ?? "1");
const clips = (params.get("clips") ?? "").split(",").filter(Boolean);
const loader = new GLTFLoader();

/** Level of detail of a mesh: from the nearest `<part>__lod<f>` node at or above it. */
function levelOf(o: Object3D | null): number {
  for (; o; o = o.parent) {
    const m = /__lod(\d+)$/.exec(o.name);
    if (m) return Number(m[1]);
  }
  return 1;
}

async function compile(id: string): Promise<{ scene: Group; animations: AnimationClip[]; info: PreviewInfo; src: AssetSource }> {
  // The CLI passes absolute source paths (new files are invisible to the glob until Vite restarts).
  const file = files[ids.indexOf(id)];
  const key = file ?? Object.keys(sources).find((k) => k.endsWith(`/${id}.asset.ts`));
  if (!key) throw new Error(`no source assets/source/**/${id}.asset.ts`);
  const mod = file ? ((await import(/* @vite-ignore */ `/@fs${file}?t=${Date.now()}`)) as { default: AssetSource }) : await sources[key]!();
  const src = mod.default;
  const sourcePath = key.slice(key.indexOf("assets/source/"));
  const compiled = compileAsset(src, islandPalette, sourcePath, sourcePath.replace(/^assets\/source\//, "assets/runtime/").replace(/\.asset\.ts$/, ".glb"), manifest.blocks.voxelMeters);
  const buf = compiled.glb.buffer.slice(compiled.glb.byteOffset, compiled.glb.byteOffset + compiled.glb.byteLength) as ArrayBuffer;
  const gltf = await loader.parseAsync(buf, "");
  const d = compiled.definition.dimensionsVoxels;
  const triangles: Record<number, number> = {};
  gltf.scene.traverse((o) => {
    const m = o as Mesh;
    if (!m.isMesh) return;
    const level = levelOf(m);
    const g = m.geometry;
    triangles[level] = (triangles[level] ?? 0) + (g.index ? g.index.count : g.getAttribute("position").count) / 3;
  });
  return {
    src,
    scene: gltf.scene,
    animations: gltf.animations,
    info: {
      assetId: id,
      dimensionsVoxels: d,
      sizeMeters: { x: d.x * manifest.blocks.voxelMeters, y: d.y * manifest.blocks.voxelMeters, z: d.z * manifest.blocks.voxelMeters },
      footprint: src.footprint,
      voxels: compiled.stats.voxels,
      triangles,
      glbBytes: compiled.glb.byteLength,
    },
  };
}

/** The asset once per clip asked for, each held in its pose. */
function posed<T extends { scene: Group; animations: AnimationClip[] }>(item: T): T[] {
  if (!clips.length) return [item];
  return clips.map((spec) => {
    const [name, at = "0"] = spec.split(":");
    const clip = item.animations.find((c) => c.name === name);
    if (!clip) throw new Error(`no clip ${name}: ${item.animations.map((c) => c.name).join(", ")}`);
    const scene = item.scene.clone(true);
    const mixer = new AnimationMixer(scene);
    mixer.clipAction(clip).play();
    mixer.setTime(clip.duration * Number(at));
    return { ...item, scene };
  });
}

/** A copy of the asset showing one level of detail only. */
function atLevel(scene: Group, level: number): Object3D {
  const copy = scene.clone(true);
  const empty = new BufferGeometry();
  copy.traverse((o) => {
    const look = (o.userData.symbios as { variant?: { station?: string } } | undefined)?.variant?.station;
    if (station && look) o.visible = look === station;
    const m = o as Mesh;
    if (!m.isMesh) return;
    if (levelOf(m) !== level) m.geometry = empty;
    else drawAsVoxels(m);
  });
  return copy;
}

function footprintOutline(w: number, d: number, rotationCenter: Vector3): LineLoop {
  const g = new BufferGeometry();
  const y = 0.004;
  g.setAttribute("position", new Float32BufferAttribute([-w / 2, y, -d / 2, w / 2, y, -d / 2, w / 2, y, d / 2, -w / 2, y, d / 2], 3));
  const line = new LineLoop(g, new LineBasicMaterial({ color: 0xd0342c }));
  line.position.copy(rotationCenter);
  return line;
}

async function main(): Promise<void> {
  const canvas = document.querySelector<HTMLCanvasElement>("#preview")!;
  const renderer = new WebGLRenderer({ canvas, antialias: true, preserveDrawingBuffer: true });
  renderer.setPixelRatio(Math.min(2, devicePixelRatio));
  renderer.setSize(innerWidth, innerHeight, false);
  renderer.outputColorSpace = SRGBColorSpace;
  renderer.toneMapping = LinearToneMapping;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = PCFShadowMap;
  renderer.setScissorTest(true);

  const scene = new Scene();
  const l = lightingFor(time, 0.9);
  sceneUniforms.uNight.value = l.night;
  renderer.toneMappingExposure = l.exposure;
  scene.background = new Color().setRGB(...l.skyHorizon, SRGBColorSpace);
  const hemi = new HemisphereLight();
  hemi.color.setRGB(...l.hemiSky, SRGBColorSpace);
  hemi.groundColor.setRGB(...l.hemiGround, SRGBColorSpace);
  hemi.intensity = l.hemiIntensity;
  const ambient = new AmbientLight();
  ambient.color.setRGB(...l.ambientColor, SRGBColorSpace);
  ambient.intensity = l.ambientIntensity;
  const key = new DirectionalLight();
  key.color.setRGB(...l.keyColor, SRGBColorSpace);
  key.intensity = l.keyIntensity;
  key.castShadow = true;
  key.shadow.mapSize.set(2048, 2048);
  key.shadow.bias = -0.0004;
  // A soft fill from the opposite side, so the back view still shows colour (preview only).
  const fill = new DirectionalLight(0xffffff, l.keyIntensity * 0.35);
  scene.add(hemi, ambient, key, key.target, fill);

  const compiled = (await Promise.all(ids.map(compile))).flatMap(posed);
  const creature = showScale ? await compile("creature.prototype").catch(() => undefined) : undefined;

  // Layout: one row per level, assets left to right; the creature first.
  const placed = new Group();
  let maxDepth = 0;
  levels.forEach((level, row) => {
    let x = 0;
    const z = 0;
    const rowItems = [...(creature ? [{ ...creature, scale: true }] : []), ...compiled.map((c) => ({ ...c, scale: false }))];
    const rowGroup = new Group();
    for (const item of rowItems) {
      const box = new Box3().setFromObject(item.scene);
      const w = Math.max(item.info.footprint.width * manifest.blocks.volume.blockMeters, box.max.x - box.min.x);
      const obj = atLevel(item.scene, item.scale ? 1 : level);
      obj.position.set(x + w / 2, 0, z);
      rowGroup.add(obj);
      if (!item.scale) rowGroup.add(footprintOutline(item.info.footprint.width * manifest.blocks.volume.blockMeters, item.info.footprint.depth * manifest.blocks.volume.blockMeters, new Vector3(x + w / 2, 0, z)));
      maxDepth = Math.max(maxDepth, item.info.footprint.depth * manifest.blocks.volume.blockMeters, box.max.z - box.min.z);
      x += w + 1;
    }
    rowGroup.position.z = row * (maxDepth + 2.5);
    placed.add(rowGroup);
  });
  scene.add(placed);
  const bounds = new Box3().setFromObject(placed);
  const centre = bounds.getCenter(new Vector3());
  placed.position.x -= centre.x;
  placed.position.z -= centre.z;
  bounds.setFromObject(placed);
  const size = bounds.getSize(new Vector3());

  // Ground plate and the 1 m cell grid.
  const span = Math.ceil(Math.max(size.x, size.z) + 6);
  const ground = new ThreeMesh(new BoxGeometry(span, 0.25, span), new MeshStandardMaterial({ color: new Color(0x7fb24a), roughness: 1 }));
  ground.position.y = -0.125;
  ground.receiveShadow = true;
  const grid = new GridHelper(span, span, 0x3f6a26, 0x5b8a35);
  grid.position.y = 0.002;
  scene.add(ground, grid);

  const radius = Math.max(2, size.length() / 2);
  key.position.set(l.keyDir[0] * radius * 4, l.keyDir[1] * radius * 4, l.keyDir[2] * radius * 4);
  Object.assign(key.shadow.camera, { left: -radius * 1.5, right: radius * 1.5, top: radius * 1.5, bottom: -radius * 1.5, near: 0.1, far: radius * 10 });
  key.shadow.camera.updateProjectionMatrix();
  fill.position.set(-l.keyDir[0] * radius * 4, radius * 3, -l.keyDir[2] * radius * 4);

  const aspect = innerWidth / 2 / innerHeight;
  const views = [0.62, 0.62 + Math.PI].map((yaw) => {
    const cam = new PerspectiveCamera(30, aspect, 0.05, 500);
    const dist = (radius / Math.sin((15 * Math.PI) / 180)) * (aspect < 1 ? 1 / aspect : 1) * 0.95 / zoom;
    const pitch = 0.5;
    const target = new Vector3(0, size.y * (zoom > 1 ? 0.5 : 0.4), 0);
    cam.position.set(target.x + Math.sin(yaw) * Math.cos(pitch) * dist, target.y + Math.sin(pitch) * dist, target.z + Math.cos(yaw) * Math.cos(pitch) * dist);
    cam.lookAt(target);
    return cam;
  });

  const w = renderer.domElement.width / renderer.getPixelRatio();
  const h = renderer.domElement.height / renderer.getPixelRatio();
  const draw = () => {
    views.forEach((cam, i) => {
      renderer.setViewport((i * w) / 2, 0, w / 2, h);
      renderer.setScissor((i * w) / 2, 0, w / 2, h);
      renderer.render(scene, cam);
    });
  };
  draw();
  const info = compiled.map((c) => c.info);
  document.querySelector("#info")!.textContent = info
    .map(
      (i) =>
        `${i.assetId}  ${i.dimensionsVoxels.x}×${i.dimensionsVoxels.y}×${i.dimensionsVoxels.z} vox (${i.sizeMeters.x.toFixed(2)}×${i.sizeMeters.y.toFixed(2)}×${i.sizeMeters.z.toFixed(2)} m)  footprint ${i.footprint.width}×${i.footprint.depth} blocks  ${i.voxels} voxels  tris ${Object.entries(i.triangles)
          .map(([k, v]) => `L${k} ${v}`)
          .join(" / ")}  ${(i.glbBytes / 1024).toFixed(0)} KB`,
    )
    .join("\n");
  window.previewInfo = info;
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  draw();
  window.previewReady = true;
}

main().catch((e: unknown) => {
  const msg = e instanceof Error ? `${e.message}\n${e.stack ?? ""}` : String(e);
  window.previewError = msg;
  const el = document.querySelector<HTMLElement>("#error")!;
  el.textContent = msg;
  el.style.display = "block";
});
