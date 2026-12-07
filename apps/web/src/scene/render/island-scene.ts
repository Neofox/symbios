import { parse } from "@symbios/contracts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import {
  Color,
  DirectionalLight,
  FogExp2,
  Group,
  HemisphereLight,
  LinearToneMapping,
  type Object3D,
  PCFShadowMap,
  Raycaster,
  Scene,
  SRGBColorSpace,
  Vector2,
  Vector3,
  WebGLRenderer,
} from "three";
import type { StreamDriver } from "../stream/driver.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { rampIndex, type RampDir, type TerrainData, validateTerrainAssets, worldGridCellToTerrainCell } from "../terrain/terrain-data.ts";
import { AssetLibrary } from "./assets.ts";
import { CameraRig } from "./camera.ts";
import { approachCyclic, lightingFor, type LightingState } from "./daylight.ts";
import { EntityRegistry } from "./entities.ts";
import { voxelMaterial, sceneUniforms } from "./materials.ts";
import { RenderMetrics } from "./metrics.ts";
import { buildProps, type PropField } from "./props.ts";
import { buildTerrainLod, SHADOW_LAYER, type TerrainLod } from "./terrain-lod.ts";
import { buildScatter, type Scatter } from "./scatter.ts";
import { createWater, type WaterRig } from "./water.ts";
import { createFireflies, type Fireflies } from "./fireflies.ts";
import { lampStrength, lightStaticProps, setLampStrength } from "./lamplight.ts";
import { GroundContacts } from "./contact-shadows.ts";
import { FollowSightline } from "./follow-occlusion.ts";
import { ShadowRefresh } from "./shadow-refresh.ts";

export type Quality = "high" | "balanced" | "low";

export interface IslandSceneOptions {
  canvas: HTMLCanvasElement;
  /** URL prefix where assets/runtime is served (manifest.json, *.glb, terrain/*.json). */
  assetBase: string;
  terrain: TerrainData;
  quality?: Quality;
  /** Fixed device pixel ratio (benchmarks); otherwise adaptive. */
  pixelRatio?: number;
}

/** Exponential-squared haze: about 10 % at 250 m, a third of the way to white at 500 m. */
const FOG_DENSITY = 0.0013;
/** Fill light intensity as a fraction of the key (see `fill`). */
const FILL = 0.3;

const QUALITY: Record<Quality, { dprMax: number; shadow: number }> = {
  high: { dprMax: 2, shadow: 4096 },
  balanced: { dprMax: 1.5, shadow: 2048 },
  low: { dprMax: 1, shadow: 1024 },
};

/**
 * The voxel island renderer. Imperative Three.js (no React reconciliation on
 * the per-frame path). Reads world state from a StreamDriver and draws it; it
 * owns no simulation: time of day, poses, growth and inventories all come from
 * the stream.
 */
export class IslandScene {
  readonly renderer: WebGLRenderer;
  readonly scene = new Scene();
  readonly rig = new CameraRig();
  readonly interp = new PoseInterpolator();
  readonly lib: AssetLibrary;
  readonly terrain: TerrainData;
  readonly ramps: Map<number, RampDir>;
  readonly entities: EntityRegistry;
  readonly metrics: RenderMetrics;
  readonly key = new DirectionalLight(0xffffff, 2.5);
  readonly hemi = new HemisphereLight(0xffffff, 0x444444, 1);
  /**
   * Shadowless sky bounce from the side away from the sun. Without it, walls
   * turned from the key get hemisphere light only and read as black slits
   * (about 1:5 against sunlit faces); with it, about 1:2.5, the painted look.
   */
  readonly fill = new DirectionalLight(0xffffff, 0);
  readonly static = new Group();
  water: WaterRig | undefined;
  fireflies: Fireflies | undefined;
  driver: StreamDriver | undefined;
  #detachStream: (() => void) | undefined;
  lighting: LightingState;
  timeOfDay = 0.42;
  daylight = 0.8;
  /** The follow camera can reveal the structure sheltering or obscuring its subject. */
  autoCutaway = true;
  selected: string | undefined;
  readonly quality: Quality;
  #dpr: number;
  readonly #fixedDpr: boolean;
  #last = 0;
  #adaptTimer = 0;
  readonly #shadows = new ShadowRefresh();
  readonly #sightline = new FollowSightline();
  readonly #screen = new Vector3();
  #casterRevision = -1;
  #contacts: GroundContacts | undefined;
  #propLights: ReturnType<typeof lightStaticProps> = [];
  props: PropField | undefined;
  /** Milliseconds per startup step, for the dev HUD and the perf report. */
  readonly loadTimings: Record<string, number> = {};
  readonly #ray = new Raycaster();
  readonly #background = new Color();
  #scatter: Scatter | undefined;
  #terrain: TerrainLod | undefined;
  #footprintKey = "";

  constructor(opts: IslandSceneOptions) {
    this.quality = opts.quality ?? "high";
    this.terrain = opts.terrain;
    this.ramps = rampIndex(opts.terrain);
    this.renderer = new WebGLRenderer({ canvas: opts.canvas, antialias: true, powerPreference: "high-performance", stencil: false });
    this.renderer.outputColorSpace = SRGBColorSpace;
    this.renderer.toneMapping = LinearToneMapping;
    this.renderer.toneMappingExposure = 1.05;
    this.renderer.shadowMap.enabled = true;
    this.renderer.shadowMap.autoUpdate = false;
    this.renderer.shadowMap.type = PCFShadowMap;
    this.#fixedDpr = opts.pixelRatio !== undefined;
    this.#dpr = opts.pixelRatio ?? Math.min(globalThis.devicePixelRatio || 1, QUALITY[this.quality].dprMax);
    this.renderer.setPixelRatio(this.#dpr);
    this.metrics = new RenderMetrics(this.renderer);
    this.lib = new AssetLibrary(opts.assetBase);
    this.entities = new EntityRegistry(this.lib, this.terrain, this.ramps);
    this.lighting = lightingFor(this.timeOfDay, this.daylight);

    const q = QUALITY[this.quality];
    this.key.castShadow = true;
    // Painted shadows: a shadowed wall keeps 30 % of the sun, so deep notches in
    // cliffs and the quarry read as shade, not as black slits.
    this.key.shadow.intensity = 0.7;
    this.key.shadow.mapSize.set(q.shadow, q.shadow);
    const s = 34;
    Object.assign(this.key.shadow.camera, { left: -s, right: s, top: s, bottom: -s, near: 1, far: 160 });
    this.key.shadow.bias = -0.0004;
    this.key.shadow.normalBias = 0;
    this.key.shadow.radius = 2;
    this.key.shadow.camera.updateProjectionMatrix();
    // The shadow pass also sees the coarse terrain (terrain-lod.ts).
    this.key.shadow.camera.layers.enable(SHADOW_LAYER);
    this.scene.add(this.key, this.key.target, this.hemi, this.fill, this.fill.target);
    this.scene.fog = new FogExp2(0xcfe6f5, 0.0);
    this.scene.background = this.#background;
    this.scene.add(this.static, this.entities.group);
  }

  async init(world = parse("WorldManifest", islandManifest)): Promise<void> {
    let t0 = performance.now();
    const lap = (name: string) => {
      const now = performance.now();
      this.loadTimings[name] = Math.round(now - t0);
      t0 = now;
    };
    const catalog = await this.lib.loadManifest();
    validateTerrainAssets(this.terrain, world, catalog);
    lap("manifest");
    // Terrain chunks, meshed from the shared data at startup, two colour levels each.
    this.#terrain = buildTerrainLod(this.terrain, voxelMaterial({ fx: false }));
    this.static.add(this.#terrain.group);
    lap("terrain");
    this.water = createWater(this.terrain);
    this.scene.add(this.water.sky, this.water.sea);
    this.scene.add(this.water.inland, this.water.falls);
    lap("water");
    // Authored props and forests (proposed as world entities, P1), instanced per asset.
    this.props = await buildProps(this.terrain, this.lib, this.ramps);
    this.static.add(this.props.group);
    this.#propLights = lightStaticProps(this.props.group);
    this.#contacts = new GroundContacts(this.terrain, this.ramps, this.lib);
    this.scene.add(this.#contacts.group);
    lap("props");
    // Cosmetic scatter: instanced tufts, flowers, pebbles.
    this.#scatter = await buildScatter(this.terrain, this.lib, this.ramps);
    this.static.add(this.#scatter.group);
    lap("scatter");
    this.fireflies = createFireflies(this.terrain);
    this.scene.add(this.fireflies.points);
    this.static.updateMatrixWorld(true);
    // Static geometry never moves: skip per-frame matrix updates.
    this.static.traverse((o) => {
      o.matrixAutoUpdate = false;
    });
    this.resize();
    lap("finish");
  }

  /** Per-category visibility counters for the perf report. */
  stats(): { terrain: ReturnType<TerrainLod["stats"]> | undefined; props: ReturnType<PropField["stats"]> | undefined; scatter: ReturnType<Scatter["stats"]> | undefined } {
    return { terrain: this.#terrain?.stats(), props: this.props?.stats(), scatter: this.#scatter?.stats() };
  }

  attach(driver: StreamDriver): void {
    if (this.driver === driver) return;
    for (const id of this.interp.visuals.keys()) this.entities.creature(id)?.resetWaterContact();
    this.water?.clearRipple();
    this.#shadows.invalidate();
    this.#detachStream?.();
    this.driver = driver;
    this.#detachStream = driver.addListener({
      hello: () => this.interp.onHello(),
      snapshot: (s, w) => {
        this.interp.onSnapshot(s, w);
        this.water?.clearRipple();
        this.#shadows.invalidate();
      },
      delta: (d, w) => this.interp.onDelta(d, w),
      heartbeat: (t, w) => this.interp.onHeartbeat(t, w),
    });
  }

  resize(): void {
    const c = this.renderer.domElement;
    const w = c.clientWidth || 1;
    const h = c.clientHeight || 1;
    this.renderer.setSize(w, h, false);
    this.rig.setAspect(w / h);
    this.#shadows.invalidate();
  }

  setPixelRatio(dpr: number): void {
    this.#dpr = dpr;
    this.renderer.setPixelRatio(dpr);
    this.resize();
  }

  get pixelRatio(): number {
    return this.#dpr;
  }

  /** One frame. `now` is the wall clock (performance.now()). */
  frame(now: number): void {
    const dtMs = this.#last ? Math.min(250, now - this.#last) : 16;
    this.#last = now;
    const dt = dtMs / 1000;
    this.metrics.beginFrame(now);
    const t0 = performance.now();

    const d = this.driver;
    if (d) {
      d.tick(now);
      this.interp.setFrozen(d.info.phase !== "live");
      const env = d.store.environment;
      if (env) {
        this.timeOfDay = approachCyclic(this.timeOfDay, env.timeOfDay, 2.5, dt);
        this.daylight += (env.daylight - this.daylight) * (1 - Math.exp(-dt * 2));
      }
    }
    this.interp.update(now, dtMs);
    sceneUniforms.uTime.value += dt;

    const l = (this.lighting = lightingFor(this.timeOfDay, this.daylight));
    sceneUniforms.uNight.value = l.night;
    const lamps = lampStrength(l.sunElevation);
    for (const lamp of this.#propLights) setLampStrength(lamp, lamps);
    let sprout: Object3D | undefined;
    if (d) {
      this.entities.sync(d.store, this.interp, dt, lamps);
      this.#hideScatterUnderStructures();
      for (const [id, pose] of this.interp.visuals) {
        const creature = this.entities.creature(id);
        if (!creature) continue;
        sprout = this.entities.object(id);
        const action = pose.activity;
        if (action?.kind !== "drink" || action.phase !== "perform") continue;
        const target = action.targetPosition ?? (action.targetEntityId ? d.store.entities.get(action.targetEntityId)?.transform.position : undefined);
        const live = d.info.phase === "live" && d.store.status?.simulation === "running";
        const hit = creature.reachWater(pose, this.terrain, target, d.store.epoch, live);
        if (hit) this.water?.ripple(hit);
      }
    }
    this.#contacts?.update(sprout);
    this.fireflies?.update(dt, l.night);
    this.rig.update(dt);
    this.#applyLighting(l);
    // Aerial perspective: distant land and sea fade into the horizon colour.
    (this.scene.fog as FogExp2).density = this.rig.cur.perspective ? FOG_DENSITY : 0;
    const cam = this.rig.active;
    cam.updateMatrixWorld();
    const followed = this.rig.follow && this.entities.object(this.rig.follow.id);
    const sightline = this.#sightline.update(cam, followed?.position);
    this.entities.updateOcclusion(sightline, dt, this.autoCutaway);
    this.water?.sky.position.copy(cam.position);
    this.#terrain?.update(cam, this.renderer.domElement.height);
    this.props?.update(cam, this.renderer.domElement.height, sightline, dt);
    this.#scatter?.update(cam, this.renderer.domElement.height);
    if (this.entities.shadowRevision !== this.#casterRevision) {
      this.#shadows.invalidate();
      this.#casterRevision = this.entities.shadowRevision;
    }
    let sproutVisible = false;
    if (sprout) {
      this.#screen.copy(sprout.position);
      this.#screen.y += .8;
      this.#screen.project(cam);
      sproutVisible = Math.abs(this.#screen.x) < 1.1 && Math.abs(this.#screen.y) < 1.1 && Math.abs(this.#screen.z) <= 1;
    }
    this.renderer.shadowMap.needsUpdate = this.#shadows.shouldRefresh(now, this.rig.cur, l.keyDir, sproutVisible);
    this.renderer.render(this.scene, cam);
    const cpu = performance.now() - t0;
    this.metrics.endFrame(cpu);
    this.#adapt(dt, cpu);
  }

  #applyLighting(l: LightingState): void {
    // The shadow box follows the camera target and grows with the view, snapped
    // to whole shadow texels so edges do not shimmer while the camera moves.
    const half = Math.min(200, Math.max(18, this.rig.cur.height * 0.8));
    const texel = (2 * half) / this.key.shadow.mapSize.x;
    const cx = Math.round(this.rig.cur.target[0] / texel) * texel;
    const cz = Math.round(this.rig.cur.target[2] / texel) * texel;
    const reach = half + 120;
    this.key.position.set(cx + l.keyDir[0] * reach, l.keyDir[1] * reach, cz + l.keyDir[2] * reach);
    this.key.target.position.set(cx, 0, cz);
    this.key.target.updateMatrixWorld();
    const sc = this.key.shadow.camera;
    if (sc.right !== half) {
      Object.assign(sc, { left: -half, right: half, top: half, bottom: -half, near: 1, far: reach * 2 + 60 });
      sc.updateProjectionMatrix();
    }
    this.key.color.setRGB(...l.keyColor, SRGBColorSpace);
    this.key.intensity = l.keyIntensity;
    this.hemi.color.setRGB(...l.hemiSky, SRGBColorSpace);
    this.hemi.groundColor.setRGB(...l.hemiGround, SRGBColorSpace);
    this.hemi.intensity = l.hemiIntensity;
    // Fill: opposite the sun's azimuth, from 40° up, tinted like the sky.
    const fx = -l.keyDir[0];
    const fz = -l.keyDir[2];
    const fl = Math.hypot(fx, fz) || 1;
    this.fill.position.set(cx + (fx / fl) * 100, 84, cz + (fz / fl) * 100);
    this.fill.target.position.set(cx, 0, cz);
    this.fill.target.updateMatrixWorld();
    this.fill.color.setRGB(...l.hemiSky, SRGBColorSpace);
    this.fill.intensity = l.keyIntensity * FILL;
    (this.scene.fog as FogExp2).color.setRGB(...l.fog, SRGBColorSpace);
    this.#background.setRGB(...l.fog, SRGBColorSpace);
    this.renderer.toneMappingExposure = l.exposure;
    this.water?.update(l);
  }

  /** Grass and flowers never poke through floors: hide scatter on construction footprints. */
  #hideScatterUnderStructures(): void {
    const store = this.driver?.store;
    if (!store || !this.#scatter) return;
    let key = "";
    for (const e of store.entities.values()) {
      const c = e.construction;
      if (c) key += `${c.anchor.x},${c.anchor.z},${c.footprint.width},${c.footprint.depth},${c.rotation};`;
    }
    if (key === this.#footprintKey) return;
    this.#footprintKey = key;
    const cells = new Set<number>();
    for (const e of store.entities.values()) {
      const c = e.construction;
      if (!c) continue;
      const odd = c.rotation % 2 === 1;
      const w = odd ? c.footprint.depth : c.footprint.width;
      const dd = odd ? c.footprint.width : c.footprint.depth;
      const [ax, az] = worldGridCellToTerrainCell(this.terrain, c.anchor.x, c.anchor.z);
      for (let z = az; z < az + dd; z++) for (let x = ax; x < ax + w; x++) cells.add(z * this.terrain.gridWidth + x);
    }
    this.#scatter.hideCells(cells);
  }

  #adapt(dt: number, cpu: number): void {
    if (this.#fixedDpr) return;
    this.#adaptTimer += dt;
    if (this.#adaptTimer < 2) return;
    this.#adaptTimer = 0;
    const m = this.metrics.snapshot(this.renderer);
    const max = Math.min(globalThis.devicePixelRatio || 1, QUALITY[this.quality].dprMax);
    // Below 30 fps sustained: lower resolution; comfortably above 55: restore.
    if ((m.intervalP95 > 34 || cpu > 25) && this.#dpr > 1) this.setPixelRatio(Math.max(1, this.#dpr - 0.25));
    else if (m.intervalP95 < 19 && this.#dpr < max) this.setPixelRatio(Math.min(max, this.#dpr + 0.25));
  }

  /** Entity under a canvas-relative pixel, for inspection. */
  pick(x: number, y: number): string | undefined {
    const c = this.renderer.domElement;
    const ndc = new Vector2((x / c.clientWidth) * 2 - 1, -(y / c.clientHeight) * 2 + 1);
    this.#ray.setFromCamera(ndc, this.rig.active);
    return this.entities.pick(this.#ray);
  }

  dispose(): void {
    this.#detachStream?.();
    this.#contacts?.dispose();
    this.water?.dispose();
    this.renderer.dispose();
  }
}
