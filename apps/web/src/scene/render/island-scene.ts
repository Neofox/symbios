import { parse, type AssetManifest, type BlockPos, type Environment, type LabFrame, type LabLayer, type WorldManifest } from "@symbios/contracts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import {
  AmbientLight,
  BoxGeometry,
  type Camera,
  Color,
  DirectionalLight,
  FogExp2,
  Group,
  HemisphereLight,
  type Intersection,
  LinearToneMapping,
  type Material,
  Mesh,
  type Object3D,
  PCFShadowMap,
  Raycaster,
  Scene,
  SRGBColorSpace,
  Vector2,
  Vector3,
  WebGLRenderer,
} from "three";
import { FieldOverlay } from "./field-overlay.ts";
import { Ground } from "../blocks/ground.ts";
import { type BlockLooks, compileLooks } from "../blocks/mesher.ts";
import type { BlockPublication, BlockSync } from "../blocks/sync.ts";
import type { StreamDriver } from "../stream/driver.ts";
import type { LabTransport } from "../stream/lab.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { AssetLibrary } from "./assets.ts";
import { validateBlockAssets } from "./block-assets.ts";
import { CameraRig } from "./camera.ts";
import { approachCyclic, clearDaylight, lightingFor, type LightingState } from "./daylight.ts";
import { VegetationLayer } from "./vegetation.ts";
import { Cutaway, veiled } from "./cutaway.ts";
import { EntityRegistry, FIXTURES } from "./entities.ts";
import { closeEnough, looksAt, type Sight } from "./indoors.ts";
import { painted, voxelMaterial, sceneUniforms } from "./materials.ts";
import { RenderMetrics } from "./metrics.ts";
import { pickVisible } from "./picking.ts";
import { buildProps, type PropField } from "./props.ts";
import { BlockTerrain, SHADOW_LAYER, underground, type BlockTerrainStats } from "./terrain-lod.ts";
import { measure, timed } from "../timing.ts";
import { Readiness } from "./readiness.ts";
import { addConstructionColumns, buildScatter, type Scatter } from "./scatter.ts";
import { createWater, type WaterRig } from "./water.ts";
import { createFalls, type FallsRig } from "./falls.ts";
import { Rain } from "./rain.ts";
import { Phenomena } from "./phenomena.ts";
import { createFireflies, type Fireflies } from "./fireflies.ts";
import { FloatingNotes } from "./notes.ts";
import { Hearts } from "./hearts.ts";
import { BeaconLight } from "./beacon.ts";
import { Rebuild } from "./rebuild.ts";
import { DRUM, type Playing, playingAt } from "../tune.ts";
import { LampRig } from "./lamp-rig.ts";
import { type Lamp, lampStrength, staticLamps } from "./lamplight.ts";
import { cloudCover, Clouds } from "./clouds.ts";
import { GroundContacts } from "./contact-shadows.ts";
import { PublicationFeed } from "./publication-gate.ts";
import { FollowSightline, sightlineFocus } from "./follow-occlusion.ts";
import { ShadowRefresh, shadowSeen } from "./shadow-refresh.ts";
import { blockShadowGround, fitSunShadow, type ShadowGround } from "./sun-shadow.ts";

export type Quality = "high" | "balanced" | "low";

export interface IslandSceneOptions {
  canvas: HTMLCanvasElement;
  manifest?: WorldManifest;
  /** URL prefix where assets/runtime is served (manifest.json, *.glb). */
  assetBase: string;
  quality?: Quality;
  /** Fixed device pixel ratio (benchmarks); otherwise adaptive. */
  pixelRatio?: number;
}

/** Exponential-squared haze: about 10 % at 250 m, a third of the way to white at 500 m. */
const FOG_DENSITY = 0.0013;
/**
 * What the hardest rain or snow adds to it: at most `most`, and no more than makes `at` over the way to the
 * target. So the hills behind a close view go pale, and the whole island is still seen.
 */
const RAIN_HAZE = { most: 0.005, at: 0.16 } as const;

/** Terrain meshing per frame while a new world builds, and once it is drawn. */
const TERRAIN_BUDGETS = { build: 12, edit: 4 } as const;
/** A draw slower than this is recorded as a `symbios:render` measure. */
const SLOW_RENDER_MILLIS = 16;

/** No frame for this long means that the tab slept. */
const ASLEEP_MILLIS = 1000;

/** The system asks for less motion. */
const calm = (): boolean => globalThis.matchMedia?.("(prefers-reduced-motion:reduce)").matches ?? false;

const message = (e: unknown): string => (e instanceof Error ? e.message : String(e));

/** Static geometry never moves: skip per-frame matrix updates. */
function freeze(o: Object3D): void {
  o.updateMatrixWorld(true);
  o.traverse((c) => {
    c.matrixAutoUpdate = false;
  });
}

/** Texels a side of the sun's shadow map, and of each of a lamp's six. */
const QUALITY: Record<Quality, { dprMax: number; shadow: number; lampShadow: number }> = {
  high: { dprMax: 2, shadow: 4096, lampShadow: 512 },
  balanced: { dprMax: 1.5, shadow: 2048, lampShadow: 512 },
  low: { dprMax: 1, shadow: 1024, lampShadow: 256 },
};

/**
 * The voxel island renderer. Imperative Three.js (no React reconciliation on
 * the per-frame path). Reads world state from a StreamDriver and the verified
 * block world from a BlockSync, and draws them; it owns no simulation: time of
 * day, poses, growth, inventories and the ground all come from the runtime.
 *
 * Every derived resource follows the sync's publications: the terrain regions,
 * water and its falls, Ground queries (feet, contacts, drinking), props, scatter,
 * fireflies and the sun's shadow bounds. A baseline or a reload replaces them all, its cleared
 * props built hidden; an edit refreshes what it touched, per changed chunk, and
 * hides the props it cleared. The old world stays drawn until its replacement is
 * built. A publication the scene cannot use sets `error` and keeps it not ready.
 */
export class IslandScene {
  readonly renderer: WebGLRenderer;
  readonly scene = new Scene();
  readonly rig = new CameraRig();
  readonly interp = new PoseInterpolator();
  readonly lib: AssetLibrary;
  readonly entities: EntityRegistry;
  readonly metrics: RenderMetrics;
  readonly key = new DirectionalLight(0xffffff, 2.5);
  readonly hemi = new HemisphereLight(0xffffff, 0x444444, 1);
  readonly ambient = new AmbientLight(0xffffff, 0);
  readonly static = new Group();
  water: WaterRig | undefined;
  /** Cube particle falls, one emitter per verified fall (plan 5, V3). */
  falls: FallsRig | undefined;
  /** Spatial queries of the verified block store: feet, contacts, water and drinking. */
  ground: Ground | undefined;
  fireflies: Fireflies | undefined;
  driver: StreamDriver | undefined;
  sync: BlockSync | undefined;
  /** Why the scene cannot draw the verified world (an invalid publication, a failed build). */
  error: string | undefined;
  /** The world manifest `init` checked the catalog and every store against. */
  world: WorldManifest;
  #fields: FieldOverlay | undefined;
  #fieldFrame: LabFrame | undefined;
  #layerRun: LabTransport | undefined;
  #catalog: AssetManifest | undefined;
  #detachStream: (() => void) | undefined;
  #detachSync: (() => void) | undefined;
  /** Generations of baselines and reloads, and what of the current one is drawn. */
  readonly #readiness = new Readiness();
  /**
   * Admits an edit only on top of the store the scene drew (B-M1); a failed edit asks the sync for
   * a reload, drawn whole, and retries it on a backoff while the scene still cannot draw.
   */
  readonly #feed = new PublicationFeed({
    check: (pub) => timed("block assets", () => validateBlockAssets(pub.store, this.world, this.#catalog!)),
    draw: (pub) => {
      const t0 = performance.now();
      this.#apply(pub);
      measure(`publish ${pub.kind}`, t0);
      this.loadTimings[`publish_${pub.kind}`] = Math.round(performance.now() - t0);
    },
    reload: () => void this.sync?.reload(),
    rejected: (detail, error) => {
      this.error = `block world: ${detail}`;
      console.warn(`block world: ${detail}`, ...(error === undefined ? [] : [error]));
    },
  });
  lighting: LightingState;
  timeOfDay = 0.42;
  /** The world's daylight without its clouds, eased. */
  clear = 0.8;
  readonly clouds = new Clouds();
  selected: string | undefined;
  readonly quality: Quality;
  #dpr: number;
  readonly #fixedDpr: boolean;
  #last = 0;
  #adaptTimer = 0;
  readonly #shadows = new ShadowRefresh();
  #sunGround: ShadowGround | undefined;
  readonly #sightline = new FollowSightline();
  /** Opens the house that the creature is in, so that one sees it there. */
  readonly cutaway = new Cutaway();
  /** Whether a house opens at all. */
  looksInside = true;
  /** The creature that a house is or would be open for. */
  #watched: string | undefined;
  #looks: BlockLooks | undefined;
  readonly #screen = new Vector3();
  readonly #seen = new Vector3();
  readonly #pageSize = new Vector2();
  readonly #creatureRoots: Object3D[] = [];
  /** Every creature and animal drawn. */
  readonly #movers: Object3D[] = [];
  readonly #notes = new FloatingNotes(!calm());
  readonly #hearts = new Hearts(!calm());
  readonly #rebuild = new Rebuild(!calm());
  /** The lamp and the beams of a lighthouse that was built up again. */
  readonly beacon = new BeaconLight(!calm());
  readonly #lamp = new Vector3();
  /** The creature that plays a tune now, and how far into it the drawn world is. */
  playing: (Playing & { readonly id: string }) | undefined;
  readonly #focus = new Vector3();
  #casterRevision = -1;
  #contacts: GroundContacts | undefined;
  readonly #lampRig: LampRig;
  #propLamps: Lamp[] = [];
  props: PropField | undefined;
  vegetation: VegetationLayer | undefined;
  #building = false;
  /** Milliseconds per startup step, for the dev HUD and the perf report. */
  readonly loadTimings: Record<string, number> = {};
  readonly #ray = new Raycaster();
  readonly #background = new Color();
  #scatter: Scatter | undefined;
  #terrain: BlockTerrain | undefined;
  #footprintKey = "";

  constructor(opts: IslandSceneOptions) {
    this.world = opts.manifest ?? parse("WorldManifest", islandManifest);
    this.quality = opts.quality ?? "high";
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
    // After the renderer's own listener: a new context has empty shadow maps.
    opts.canvas.addEventListener("webglcontextrestored", () => {
      this.#shadows.invalidate();
      this.#lampRig.invalidate();
    });
    this.metrics = new RenderMetrics(this.renderer);
    this.lib = new AssetLibrary(opts.assetBase);
    this.entities = new EntityRegistry(this.lib, this.world.blocks.volume);
    this.lighting = lightingFor(this.timeOfDay, this.clear);

    const q = QUALITY[this.quality];
    this.key.castShadow = true;
    // Full-strength shadows; shade is lit by the sky (hemisphere and ambient,
    // daylight.ts), the voxel-look study's model.
    this.key.shadow.intensity = 1;
    this.key.shadow.mapSize.set(q.shadow, q.shadow);
    // The shadow box is fitted to the view on the first frame (#placeSun).
    this.key.shadow.bias = -0.0004;
    this.key.shadow.normalBias = 0;
    this.key.shadow.radius = 2;
    this.key.shadow.camera.updateProjectionMatrix();
    // The shadow pass also sees the coarse terrain (terrain-lod.ts).
    this.key.shadow.camera.layers.enable(SHADOW_LAYER);
    // The sun's map and the lamps' are drawn each when they need it.
    this.key.shadow.autoUpdate = false;
    this.#lampRig = new LampRig(q.lampShadow);
    this.scene.add(this.key, this.key.target, this.hemi, this.ambient, this.#lampRig.group);
    this.scene.fog = new FogExp2(0xcfe6f5, 0.0);
    this.scene.background = this.#background;
    this.scene.add(this.static, this.entities.group, this.#notes.group, this.#hearts.mesh, this.#rebuild.group, this.beacon.group, this.rain.group, this.phenomena.group, this.cutaway.group);
  }

  /**
   * Loads the asset catalog and checks it against the world manifest, then sets up the drawing
   * resources that wait for the block world. Call before `attach`.
   */
  async init(world = this.world, labCatalog?: AssetManifest, inspectFields = true): Promise<void> {
    this.world = world;
    this.entities.volume = world.blocks.volume;
    this.entities.workshop = world.workshop;
    this.entities.restorations = world.restorations;
    this.entities.stepMillis = world.clock.stepMillis;
    let t0 = performance.now();
    const lap = (name: string) => {
      const now = performance.now();
      this.loadTimings[name] = Math.round(now - t0);
      t0 = now;
    };
    const catalog = await this.lib.loadManifest(labCatalog);
    if (labCatalog) {
      const v = world.blocks.volume;
      this.rig.maxPitch = 1.55;
      this.rig.panBounds = { minX: v.origin.x, maxX: v.origin.x + v.size.x * v.blockMeters,
        minZ: v.origin.z, maxZ: v.origin.z + v.size.z * v.blockMeters };
      this.#fields = new FieldOverlay(v);
      // Neutral inspection fill keeps soil and crop silhouettes readable at dusk.
      if (inspectFields) this.scene.add(this.#fields.group, new AmbientLight(0xfff0d4, 1.1));
    }
    // Catalog version, voxel size and stations now; each store's volume, materials and props on publication.
    validateBlockAssets({ worldId: world.worldId, volume: world.blocks.volume, materials: world.blocks.materials.map((m) => m.slug), props: [] }, world, catalog);
    this.#catalog = catalog;
    lap("manifest");
    // Block regions, meshed from the verified store as it arrives, two colour levels each.
    this.#looks = compileLooks(world.blocks.materials);
    this.#terrain = new BlockTerrain(this.#looks, voxelMaterial({ fx: false }));
    this.static.add(this.#terrain.group, underground(world.blocks.volume));
    this.water = createWater();
    this.scene.add(this.water.sky, this.water.group);
    this.falls = createFalls();
    this.scene.add(this.falls.group);
    this.#contacts = new GroundContacts(this.lib);
    this.scene.add(this.#contacts.group);
    this.resize();
    lap("finish");
  }

  /**
   * True once the scene draws an accepted baseline of the epoch the sync holds: its terrain regions,
   * props and scatter are all built, and nothing failed.
   */
  get ready(): boolean {
    const epoch = this.sync?.status.epoch;
    return (
      this.error === undefined &&
      this.ground !== undefined &&
      epoch !== undefined &&
      this.ground.store.epoch === epoch &&
      this.#readiness.drawn
    );
  }

  /** Private samples may be drawn only against the accepted snapshot and its drawn block edits. */
  get fieldFrame(): LabFrame | undefined { return this.#fieldFrame; }

  setLabLayer(layer: LabLayer | undefined, y?: number): void { this.#fields?.setLayer(layer, y); }
  get labLayerStatus(): string { return this.#fields?.layerStatus ?? ""; }
  updateLabLayer(run: LabTransport): void { this.#layerRun = run; }

  #processTerrain(): void {
    if (this.#readiness.terrainFrame(this.#terrain, this.ground !== undefined, TERRAIN_BUDGETS)) {
      this.#shadows.invalidate();
      this.#lampRig.invalidate();
    }
  }

  /** Prepare the replacement off screen. Leave the previous canvas untouched
   * until the new terrain, field readings and visible map can be drawn together. */
  prepareLabSwitch(run: LabTransport): boolean {
    this.#processTerrain();
    this.showFields(run.frame);
    if (!this.#fieldFrame) return false;
    if (run.playing) return true;
    this.#fields!.updateLayer(run, this.rig.active);
    return this.#fields!.layerReady;
  }

  showFields(frame: LabFrame | undefined): void {
    if (!this.#fields) return;
    const sync = this.sync?.status, d = this.driver;
    if (!this.ready || this.#terrain?.busy || sync?.state !== "live" || d?.info.phase !== "live" ||
      sync.eventCursor !== frame?.eventCursor || d.store.tick !== frame?.tick || d.store.epoch !== frame?.epoch) frame = undefined;
    if (this.#fieldFrame === frame) return;
    this.#fieldFrame = frame;
    if (frame) this.#fields.apply(frame);
    else this.#fields.clear();
    this.entities.setPlantConditions(frame?.plants ?? []);
    if (this.ground && !this.#building) this.vegetation?.setConditions(this.ground.store, frame?.plants ?? []);
  }

  /** Per-category visibility counters for the perf report. */
  stats(): { terrain: BlockTerrainStats | undefined; props: ReturnType<PropField["stats"]> | undefined; scatter: ReturnType<Scatter["stats"]> | undefined } {
    return { terrain: this.#terrain?.stats(), props: this.props?.stats(), scatter: this.#scatter?.stats() };
  }

  /**
   * Follows `driver` for entities and time, and `sync` for the block world. Detaches the previous
   * pair; the drawn world stays until the new sync publishes its baseline.
   */
  attach(driver: StreamDriver, sync: BlockSync): void {
    if (this.driver === driver && this.sync === sync) return;
    if (this.#catalog === undefined) throw new Error("IslandScene: init before attach");
    for (const id of this.interp.visuals.keys()) this.entities.creature(id)?.resetWaterContact();
    this.entities.settle();
    if (this.driver && this.#fields) {
      this.#layerRun = undefined;
      this.showFields(undefined);
      this.interp.switchLab(driver.store.simMillis, driver.store.entities.values(), performance.now());
    }
    this.#shadows.invalidate();
    this.#detachStream?.();
    this.#detachSync?.();
    this.#feed.detach();
    this.driver = driver;
    this.sync = sync;
    this.#detachStream = driver.addListener({
      hello: () => this.interp.onHello(),
      snapshot: (s, w) => {
        if (this.interp.jumpsTo(s.simMillis)) this.entities.settle();
        this.interp.onSnapshot(s, w);
        this.#shadows.invalidate();
      },
      delta: (d, w) => this.interp.onDelta(d, w),
      heartbeat: (t, w) => this.interp.onHeartbeat(t, w),
    });
    this.#detachSync = sync.subscribe({ publish: (pub) => this.#onPublish(pub) });
    // A sync that already holds a store: draw it as its baseline.
    const store = sync.store;
    if (store !== undefined) {
      const all = [...Array(store.chunkCount).keys()].filter((i) => store.isPresent(i));
      this.#onPublish({
        kind: "baseline",
        store,
        previous: undefined,
        changedChunks: all,
        changedBodies: store.water.map((b) => b.id).sort(),
        changedCells: undefined,
        cellBodies: undefined,
        changedScenery: store.clearedScenery(),
        changedPlants: store.plants.map(p => p.ownerId),
      });
    }
  }

  /** Takes one verified publication through the feed: see PublicationFeed. */
  #onPublish(pub: BlockPublication): void {
    this.#feed.receive(pub);
  }

  #apply(pub: BlockPublication): void {
    // A baseline or reload: the feed checked its assets first.
    const fresh = pub.kind !== "edit";
    // A flow edit that moved only liquid (plan 5, V5): no solid block, wet bit or prop changed, so
    // no terrain mesh, exterior column or shadow caster did either.
    const liquidOnly = this.ground?.movesOnlyLiquid(pub) === true;
    // Ground follows its own store: an edit or reload of it relabels, anything else rebuilds.
    const ground = timed("ground", () => this.ground?.update(pub) ?? Ground.fromStore(pub.store, this.world.blocks));
    // An edit whose labels could not be followed was labelled whole (T10 M5): make it visible.
    if (ground.stats.fallback) measure("ground fallback", performance.now() - ground.stats.labelMillis);
    const generation = fresh ? this.#readiness.begin() : undefined;
    if (fresh) this.error = undefined;
    this.ground = ground;
    this.entities.ground = ground;
    // The terrain still takes the new store, so the next publication follows it; nothing is remeshed.
    timed("terrain publish", () => this.#terrain!.publish(liquidOnly ? { ...pub, changedChunks: [], changedCells: [] } : pub));
    timed("water", () => this.water!.apply(ground, pub));
    timed("falls", () => this.falls!.apply(ground, pub));
    // Only an edit is drawn per changed chunk: a reload the feed redraws whole arrives as a baseline.
    const terrainChanged = fresh || (!liquidOnly && pub.changedChunks.length > 0);
    if (terrainChanged) this.cutaway.ground(ground, this.world.blocks.materials, this.#looks!);
    if (fresh) timed("contacts", () => this.#contacts!.setGround(ground, pub.store.props));
    else if (terrainChanged || pub.changedScenery.length) timed("contacts", () => this.#contacts!.update(ground, pub.store.props, pub.changedChunks));
    // The shadow ground keeps reading the previous Ground: its exterior columns are this one's.
    if (terrainChanged || this.#sunGround === undefined) this.#sunGround = timed("shadow ground", () => blockShadowGround(ground));
    if (fresh || this.fireflies === undefined) {
      this.fireflies?.dispose();
      this.fireflies = timed("fireflies", () => createFireflies(ground));
      this.scene.add(this.fireflies.points);
    } else timed("fireflies", () => this.fireflies!.reground(ground, pub.changedChunks, pub.changedBodies));
    if (generation !== undefined) void this.#buildStatic(generation);
    else if (!this.#building) {
      this.vegetation?.sync(pub.store, pub.changedPlants ?? []);
      this.#scatter?.setGround(ground, pub.changedChunks, pub.changedPlants);
      // A baseline or reload builds its props from its store, cleared ones hidden (#buildStatic).
      this.props?.hide(pub.changedScenery.filter((id) => pub.store.isCleared(id)));
    }
    // Water is no shadow caster: a liquid-only edit leaves the shadow map as it is.
    if (terrainChanged || pub.changedScenery.some(id => pub.store.isCleared(id))) this.#shadows.invalidate();
  }

  /** Props and scatter of a new world, built aside, then swapped for the old ones. */
  async #buildStatic(generation: number): Promise<void> {
    this.#building = true;
    let vegetation: VegetationLayer | undefined;
    try {
      const built = this.ground!;
      const assets = this.world.vegetation.species.flatMap(s => s.stages.flatMap(stage => stage.assets));
      vegetation = await VegetationLayer.load(this.lib, assets, this.driver?.store.entities);
      if (!this.#readiness.current(generation)) return;
      let start = performance.now();
      const props = await buildProps(built.store.props, this.lib, id => !!built.store.plant(id));
      measure("props", start);
      if (!this.#readiness.current(generation)) {
        props.dispose();
        return;
      }
      start = performance.now();
      const scatter = await buildScatter(built, this.lib);
      measure("scatter", start);
      if (!this.#readiness.current(generation)) {
        props.dispose();
        scatter.dispose();
        return;
      }
      start = performance.now();
      await this.#precompile(props.group, scatter.group, await this.#openHouse());
      measure("precompile", start);
      if (!this.#readiness.current(generation)) {
        props.dispose();
        scatter.dispose();
        return;
      }
      // An edit that landed while the props and scatter were built.
      if (this.ground !== built) {
        scatter.setGround(this.ground!);
        props.hide(this.ground!.store.clearedScenery());
      }
      const current = this.ground!.store;
      vegetation.sync(current, current.plants.map(p => p.ownerId));
      this.vegetation?.dispose();
      this.vegetation = vegetation;
      this.props?.dispose();
      this.#scatter?.dispose();
      this.props = props;
      this.#scatter = scatter;
      this.static.add(props.group, scatter.group, vegetation.group);
      freeze(props.group);
      freeze(scatter.group);
      this.#propLamps = staticLamps(props.group);
      this.#footprintKey = "";
      this.#readiness.staticBuilt(generation);
      this.#shadows.invalidate();
    } catch (e) {
      if (this.#readiness.current(generation)) this.error = `props and scatter: ${message(e)}`;
      console.error(e);
    } finally {
      if (this.#readiness.current(generation)) this.#building = false;
      if (this.vegetation !== vegetation) vegetation?.dispose();
    }
  }

  #spare: Group | undefined;

  /** Something in each material that only an open house needs, so that the first one opens without a wait. */
  async #openHouse(): Promise<Group> {
    if (this.#spare) return this.#spare;
    const spare = new Group(), block = painted(new BoxGeometry().deleteAttribute("normal").deleteAttribute("uv"), "#ffffff");
    spare.add(...this.cutaway.materials.map((material) => new Mesh(block, material)));
    for (const id of FIXTURES) if (this.lib.definition(id)) spare.add(AssetLibrary.instantiate(await this.lib.get(id)));
    spare.traverse((part) => {
      if (part instanceof Mesh && part.geometry !== block) part.material = veiled(part.material as Material, { value: 1 });
    });
    return this.#spare = spare;
  }

  /**
   * Compiles the shader programs that drawing `incoming` will need before it joins the scene, in
   * parallel where the GPU allows (KHR_parallel_shader_compile), so the swap frame does not stall
   * on compiles. Lamps never change a program: their lights are always there (lamp-rig.ts).
   */
  async #precompile(...incoming: Object3D[]): Promise<void> {
    const staged = new Scene();
    staged.fog = this.scene.fog;
    staged.add(...incoming);
    await this.renderer.compileAsync(staged, this.rig.active, this.scene);
    for (const o of incoming) staged.remove(o);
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

  #labTime = 0;
  /** The world's time at the last frame. */
  #simMillis = 0;
  readonly rain = new Rain();
  /** Thunder, fog, rainbows, falling stars and northern lights, when the world says so. */
  readonly phenomena = new Phenomena();
  /** For trying out a sky that the world does not have now (dev/pretend-sky.ts): what is drawn in place of its weather. */
  pretend: ((env: Environment) => Environment) | undefined;
  /** The world's time that the last frame drew. */
  drawnMillis = 0;

  /** A paused experiment still accepts camera input. */
  frame(now: number, lab?: "playing" | "paused"): void {
    const dtMs = this.#last ? Math.min(250, now - this.#last) : 16;
    // A tab that slept missed the walk to what it now shows.
    if (this.#last && now - this.#last > ASLEEP_MILLIS) this.entities.settle();
    this.#last = now;
    const dt = dtMs / 1000;
    this.metrics.beginFrame(now);
    const t0 = performance.now();

    const d = this.driver;
    const probe = this.#fieldFrame?.probe;
    const told = lab ? (probe?.status === "ok" ? probe.weather : undefined) : d?.store.environment;
    const env = told && this.pretend ? this.pretend(told) : told;
    if (d) {
      // Only the regular observer expects unsolicited heartbeats. A lab socket
      // waits at the last requested tick and times out outstanding requests itself.
      if (!lab) d.tick(now);
      this.interp.setFrozen(d.info.phase !== "live");
      const clock = d.store.environment;
      if (clock) this.timeOfDay = approachCyclic(this.timeOfDay, clock.timeOfDay, 2.5, dt);
    }
    this.interp.update(now, lab === "paused" ? 0 : dtMs);
    const effectsDt = lab === "paused" ? 0 : dt;
    // A paused lab plays only its single steps. The interpolator's clock runs on, so the world's own tells.
    const simMillis = d?.store.simMillis ?? 0;
    const stepped = Math.max(0, Math.min(250, simMillis - this.#simMillis)) / 1000;
    this.#simMillis = simMillis;
    sceneUniforms.uTime.value += effectsDt;

    // The time drawn never runs past the world's own: a paused lab's clouds stand still.
    this.drawnMillis = Math.min(this.interp.renderTime, simMillis);
    const jumped = d !== undefined && this.clouds.update(this.drawnMillis, env, dt, lab === "paused" ? "still" : lab === "playing" ? "free" : "live");
    if (env) this.clear += (clearDaylight(env.daylight, cloudCover(env)) - this.clear) * (jumped ? 1 : 1 - Math.exp(-dt * 2));
    const l = (this.lighting = this.phenomena.update({ simMillis: this.drawnMillis, seconds: effectsDt, jumped, env },
      lightingFor(this.timeOfDay, this.clear, this.clouds.cover), this.rig, this.ground, this.renderer.domElement, this.renderer));
    sceneUniforms.uNight.value = l.night;
    const lamps = lampStrength(l.sunElevation);
    for (const lamp of this.#propLamps) lamp.strength = lamps;
    const creatures = this.#creatureRoots;
    creatures.length = 0;
    this.#movers.length = 0;
    this.playing = undefined;
    if (d) {
      this.entities.sync(d.store, this.interp, dt, lamps, lab && { playing: lab === "playing", played: lab === "playing" ? dt : stepped });
      this.#movers.push(...this.entities.movers());
      this.#hideScatterUnderStructures();
      for (const [id, pose] of this.interp.visuals) {
        const creature = this.entities.creature(id);
        if (!creature) continue;
        const root = this.entities.object(id);
        if (root) creatures.push(root);
        const action = pose.activity;
        const playing = playingAt(action, this.interp.renderTime, this.world.clock.stepMillis);
        this.#notes.follow(id, playing, playing && this.entities.instrumentEnd(id, this.#screen));
        if (playing) this.playing ??= { ...playing, id, ...(pose.heldItem === DRUM && { drum: true }) };
        if (action?.kind !== "drink" || action.phase !== "perform") continue;
        const marker = action.targetEntityId ? d.store.entities.get(action.targetEntityId) : undefined;
        const target = d.store.targetPosition(action);
        if (!target || !this.ground) continue;
        let body = marker?.waterBodyId;
        if (action.targetPosition) {
          // Go pins the exact source cell, even when a marker names the pond.
          const { origin, blockMeters } = this.ground.store.volume;
          const source = this.ground.waterAtCell({
            x: Math.floor((target.x - origin.x) / blockMeters),
            y: Math.floor((target.y - origin.y) / blockMeters),
            z: Math.floor((target.z - origin.z) / blockMeters),
          });
          if (!source || (body && body !== source.id)) continue;
          body = source.id;
        }
        if (!body) continue;
        const live = d.info.phase === "live" && d.store.status?.simulation === "running";
        creature.reachWater(pose, this.ground, target, d.store.epoch, live, body);
      }
    }
    this.#contacts?.trackFeet(this.#movers);
    this.fireflies?.update(effectsDt, l.night, this.renderer.domElement.height);
    this.rig.update(dt);
    this.cutaway.update(this.#sight(), dt, this.#terrain!);
    const { active: open, indoors } = this.cutaway;
    this.entities.conceal(open ? (x, y, z) => indoors.covers(x, y, z) : undefined, dt);
    this.#notes.update(effectsDt, this.rig.cur.yaw);
    this.#hearts.follow(this.entities.deeds, (id, out) => this.entities.overHead(id, out));
    this.#hearts.update(effectsDt, this.rig.cur.yaw);
    this.#rebuild.update(this.entities.brought, (id) => this.entities.standOf(id));
    if (lab) this.#labTime += effectsDt * 1000;
    const weather = this.ready && d?.info.phase === "live" && d.store.epoch === this.ground?.store.epoch ? env : undefined;
    this.rain.update((lab ? this.#labTime : now) / 1000, jumped ? Infinity : dt, this.rig, weather, this.ground, l, open ? this.cutaway.shelter : undefined);
    this.falls?.update(lab ? this.#labTime : now, l);
    const lamp = this.entities.beacon(this.#lamp);
    this.beacon.update(lamp && { at: lamp }, { simMillis: this.drawnMillis, seconds: effectsDt, jumped, sunElevation: l.sunElevation, rain: this.rain.amount, height: this.renderer.domElement.height });
    this.#applyLighting(l);
    // Aerial perspective: distant land and sea fade into the horizon colour.
    const haze = this.rain.amount * Math.min(RAIN_HAZE.most, RAIN_HAZE.at / this.rig.distance);
    (this.scene.fog as FogExp2).density = this.rig.cur.perspective ? FOG_DENSITY + haze : 0;
    const cam = this.rig.active;
    cam.updateMatrixWorld();
    // Match page extents to this frame's eased camera, including while paused.
    if (lab && this.#layerRun) this.#fields?.updateLayer(this.#layerRun, cam);
    const followed = this.rig.follow && this.entities.object(this.rig.follow.id);
    const sightline = this.#sightline.update(cam, sightlineFocus(this.rig.cur, followed?.position, this.#focus), this.cutaway.places);
    this.entities.updateOcclusion(sightline, dt);
    this.water?.sky.position.copy(cam.position);
    this.#processTerrain();
    this.#terrain?.update(cam, this.renderer.domElement.height);
    this.props?.update(cam, this.renderer.domElement.height, sightline, dt);
    this.vegetation?.update(cam, this.renderer.domElement.height, sightline, dt);
    this.vegetation?.flyBees(this.rig.persp.position, this.drawnMillis, weather);
    this.#shadows.vegetation(this.vegetation?.shadowRevision);
    this.#scatter?.update(cam, this.renderer.domElement.height);
    if (this.entities.shadowRevision !== this.#casterRevision) {
      this.#shadows.invalidate();
      this.#lampRig.invalidate();
      this.#casterRevision = this.entities.shadowRevision;
    }
    // Any creature on screen, and an animal near the view's middle, animates its shadow, so the map refreshes at the close-up rate.
    let moverVisible = false;
    for (const root of this.#movers) {
      if (!creatures.includes(root) && !shadowSeen(root.position.x, root.position.z, this.rig.cur)) continue;
      this.#screen.copy(root.position);
      this.#screen.y += .8;
      this.#screen.project(cam);
      if (Math.abs(this.#screen.x) < 1.1 && Math.abs(this.#screen.y) < 1.1 && Math.abs(this.#screen.z) <= 1) {
        moverVisible = true;
        break;
      }
    }
    const refresh = this.#shadows.shouldRefresh(now, this.rig.cur, l.keyDir, moverVisible);
    // The sun (direction and shadow box) moves only with a refreshed map, so the map always matches it.
    if (refresh && this.#sunGround !== undefined) this.#placeSun(l, cam, this.#sunGround);
    if (refresh) this.key.shadow.needsUpdate = true;
    const lampsStirred = this.#lampRig.update({ lamps: [...this.#propLamps, ...this.entities.lamps()], focus: this.rig.cur.target, ground: this.ground, creatures: this.#movers }, now, dt);
    this.renderer.shadowMap.needsUpdate = refresh || lampsStirred;
    const r0 = performance.now();
    this.renderer.render(this.scene, cam);
    // A slow draw (shader compiles, first uploads) shows in the load profile.
    if (performance.now() - r0 > SLOW_RENDER_MILLIS) measure("render", r0);
    const cpu = performance.now() - t0;
    this.metrics.endFrame(cpu);
    this.#adapt(dt, cpu);
  }

  /** The creature to open a house for: the one that is followed, or one that a close view looks at. */
  #sight(): Sight | undefined {
    if (!this.looksInside || !this.ready) return undefined;
    const { cur, follow, persp, ortho } = this.rig, open = this.cutaway.indoors.open.size > 0;
    if (!closeEnough(cur, follow !== undefined, open)) return undefined;
    let id = follow?.id, nearest = Infinity;
    if (!follow) for (const key of this.interp.visuals.keys()) {
      const at = this.entities.creature(key) && this.entities.object(key)?.position;
      if (!at || !looksAt(cur, at, key === this.#watched)) continue;
      const far = Math.hypot(at.x - cur.target[0], at.y - cur.target[1], at.z - cur.target[2]);
      if (far < nearest) [id, nearest] = [key, far];
    }
    this.#watched = id;
    return {
      feet: id === undefined ? undefined : this.entities.object(id)?.position,
      eye: (cur.perspective ? persp : ortho).position,
      fixtures: (cells) => new Set([...this.entities.fixtures()].map(({ x, y, z }) => cells.key(x, y, z))),
    };
  }

  /** Points the sun and fits its shadow box to everything the camera sees (sun-shadow.ts). */
  #placeSun(l: LightingState, cam: Camera, ground: ShadowGround): void {
    const f = fitSunShadow(cam, l.keyDir, ground, this.key.shadow.mapSize.x);
    this.key.position.set(...f.position);
    this.key.target.position.set(...f.target);
    this.key.target.updateMatrixWorld();
    const sc = this.key.shadow.camera;
    Object.assign(sc, { left: -f.half, right: f.half, top: f.half, bottom: -f.half, near: f.near, far: f.far });
    sc.updateProjectionMatrix();
  }

  #applyLighting(l: LightingState): void {
    this.key.color.setRGB(...l.keyColor, SRGBColorSpace);
    this.key.intensity = l.keyIntensity;
    this.hemi.color.setRGB(...l.hemiSky, SRGBColorSpace);
    this.hemi.groundColor.setRGB(...l.hemiGround, SRGBColorSpace);
    this.hemi.intensity = l.hemiIntensity;
    this.ambient.color.setRGB(...l.ambientColor, SRGBColorSpace);
    this.ambient.intensity = l.ambientIntensity;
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
      if (c) addConstructionColumns(cells, c, this.entities.volume);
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

  #setPickRay(x: number, y: number): void {
    const c = this.renderer.domElement;
    const ndc = new Vector2((x / c.clientWidth) * 2 - 1, -(y / c.clientHeight) * 2 + 1);
    const camera = this.rig.active;
    this.#ray.setFromCamera(ndc, camera);
    // Clip to the drawn frustum, even on a slanted ray towards the horizon.
    const depth = this.#ray.ray.direction.dot(camera.getWorldDirection(this.#screen));
    this.#ray.near = camera.near / depth;
    this.#ray.far = camera.far / depth;
  }

  /** The nearest block that is seen under the pick ray. Where a house is open, the ray goes through what is not there. */
  #pickBlock(): Intersection | undefined {
    const drawn = this.#terrain!.group.children.filter(mesh => mesh.visible);
    const hits = this.#ray.intersectObjects([...drawn, ...this.cutaway.group.children], false);
    return this.cutaway.active ? hits.find(({ point, face }) => !face || !this.cutaway.seenThrough(point, face.normal)) : hits[0];
  }

  pick(x: number, y: number): string | undefined {
    const target = this.pickTarget(x, y);
    return typeof target === "string" && target !== "sea" ? target : undefined;
  }

  /** A visible entity or scenery ID, a solid or liquid cell, or "sea" beyond the island volume. */
  pickTarget(x: number, y: number): string | BlockPos | undefined {
    // A paused recording can have a stale clock and still show a coherent, verified frame.
    const phase = this.driver?.info.phase;
    if (!this.ready || !this.#terrain || this.#terrain.busy || this.sync?.status.state !== "live" ||
        (phase !== "live" && phase !== "stale") || this.driver?.store.epoch !== this.ground?.store.epoch) return undefined;
    this.#setPickRay(x, y);
    return pickVisible(this.#ray, this.#pickBlock(), this);
  }

  /**
   * Where a thing's top is on the page, and how tall the thing looks there, in CSS pixels. Nothing while
   * its top is out of the picture. It reads no layout, so it may run every frame.
   */
  spotOf(id: string, heightMeters: number): { x: number; y: number; tall: number } | undefined {
    const at = this.entities.seenAt(id, this.#seen);
    if (!at) return undefined;
    const { x: w, y: h } = this.renderer.getSize(this.#pageSize);
    const foot = this.#screen.copy(at).project(this.rig.active).y;
    this.#screen.copy(at).y += heightMeters;
    const { x, y, z } = this.#screen.project(this.rig.active);
    if (Math.abs(x) > 1 || Math.abs(y) > 1 || Math.abs(z) > 1) return undefined;
    return { x: ((x + 1) / 2) * w, y: ((1 - y) / 2) * h, tall: ((y - foot) / 2) * h };
  }

  /** How far a thing is from the eye in metres, and where it is from left to right: -1 to 1. The map view hears like the other one. */
  hear(id: string): { distance: number; pan: number } | undefined {
    const at = this.entities.object(id)?.position;
    if (!at) return undefined;
    const distance = this.rig.persp.position.distanceTo(at);
    return { distance, pan: Math.max(-1, Math.min(1, this.#screen.copy(at).project(this.rig.active).x)) };
  }

  /** Pick the drawn block face, or the selected plant's root if its model is in front. */
  pickSupport(x: number, y: number): BlockPos | undefined {
    if (!this.#fields || !this.ready || !this.#terrain || this.#terrain.busy) return undefined;
    this.#setPickRay(x, y);
    if (this.#fields.sliceY !== undefined) return this.#fields.sliceSupport(this.#ray.ray);
    const hit = this.#pickBlock();
    const owner = this.vegetation?.pick(this.#ray, hit?.distance);
    if (owner) return this.ground?.store.plant(owner)?.support;
    return hit?.face ? this.ground?.supportAtFace(hit.point, hit.face.normal) : undefined;
  }

  dispose(): void {
    this.#detachStream?.();
    this.#detachSync?.();
    this.#feed.detach();
    this.#readiness.begin();
    this.#terrain?.dispose();
    this.vegetation?.dispose();
    this.props?.dispose();
    this.#scatter?.dispose();
    this.fireflies?.dispose();
    this.#notes.dispose();
    this.#hearts.dispose();
    this.#rebuild.dispose();
    this.beacon.dispose();
    this.#contacts?.dispose();
    this.water?.dispose();
    this.falls?.dispose();
    this.#lampRig.dispose();
    this.cutaway.dispose();
    this.rain.dispose();
    this.phenomena.dispose();
    this.#fields?.dispose();
    this.renderer.dispose();
  }
}
