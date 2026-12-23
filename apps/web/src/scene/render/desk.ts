import { AdditiveBlending, Box3, BoxGeometry, Color, DynamicDrawUsage, InstancedMesh, MathUtils, Mesh, MeshBasicMaterial, Object3D, ShaderMaterial, Vector3 } from "three";
import { chance, rowsAt } from "../typing.ts";

/**
 * A desk with a machine on it, while a creature sits there: the stool stands out before it, the glass
 * glows, rows of text come up on it, and its light falls on the desk and on whoever sits there. Without
 * anybody the glass is dark and the stool stands under the desk. What is on the screen follows the world's
 * time (typing.ts), so it stands still with it.
 */

const VOXEL = 1 / 16;
/** How far the stool stands out, which is how far from the desk's middle one sits, and how high its seat is. */
export const SITS_OUT = 12 * VOXEL;
export const SEAT_TOP = 6 * VOXEL;

/** Seconds from an empty desk to a lit one. */
const SECONDS = 1;
/** The stool moves in the first part of that, and the glass comes on in the rest. */
const STOOL_OUT = 0.55, GLASS_FROM = 0.5;
/** Rows of text on the glass, words in each, and one more box for the cursor. */
const ROWS = 5, WORDS = 3, BOXES = ROWS * WORDS + 1;
/** Share of a row's height that its letters take, and how far they stand out from the glass, in metres. */
const LETTERS = 0.5, STANDS_OUT = 0.006;
/** The cursor blinks with this many seconds, while the paws rest. */
const BLINK = 1.1;
/** The glass, what the creature typed on it and what the machine wrote. */
const GLASS = new Color("#1d6a5c"), TYPED = new Color("#c9ffe6"), WRITTEN = new Color("#62cfa9");
/** The light of the glass: how far it reaches in metres, and how strong it is by night and by day. */
const LIGHT = new Color("#8ff5cf"), REACH = 1.15, BY_NIGHT = 1, BY_DAY = 0.45;

const boxes = new BoxGeometry(1, 1, 1);
const still = (): void => {};

/**
 * The light of the glass, added once more to the few surfaces right before it. So it takes none of the
 * island's lamps (lamp-rig.ts), needs no shadow, and never comes through a wall.
 */
function screenLight(): ShaderMaterial {
  return new ShaderMaterial({
    name: "screen_light", vertexColors: true, transparent: true, depthWrite: false, blending: AdditiveBlending,
    polygonOffset: true, polygonOffsetFactor: -1, polygonOffsetUnits: -4,
    uniforms: { uFrom: { value: new Vector3() }, uLight: { value: new Color() } },
    vertexShader: /* glsl */ `
varying vec3 vAt;
varying vec3 vColor;
void main() {
  vColor = color.rgb;
  vAt = (modelMatrix * vec4(position, 1.0)).xyz;
  vec4 mvPosition = modelViewMatrix * vec4(position, 1.0);
  gl_Position = projectionMatrix * mvPosition;
}`,
    fragmentShader: /* glsl */ `
uniform vec3 uFrom;
uniform vec3 uLight;
varying vec3 vAt;
varying vec3 vColor;
void main() {
  vec3 way = uFrom - vAt;
  float far = length(way);
  float facing = max(dot(normalize(cross(dFdx(vAt), dFdy(vAt))), way / far), 0.0);
  float left = max(1.0 - far / ${REACH.toFixed(2)}, 0.0);
  gl_FragColor = vec4(vColor * uLight * facing * left * left, 1.0);
  #include <tonemapping_fragment>
  #include <colorspace_fragment>
}`,
  });
}

export class Desk {
  /** From 0 for a desk that nobody uses to 1 for a lit one. */
  #level = 0;
  #seen = false;
  readonly #stool: Object3D | undefined;
  readonly #under: number;
  /** Around the glass. It is seen while the screen is on. */
  readonly #lit = new Object3D();
  readonly #glow: Mesh;
  readonly #text: InstancedMesh;
  readonly #face: Box3;
  readonly #desk: Object3D;
  readonly #light = screenLight();
  /** Who sits there, and the meshes that the light is drawn on. */
  #sitter: Object3D | undefined;
  readonly #lights: Mesh[] = [];
  readonly #box = new Object3D();

  /** The desk of a model that has a screen, or nothing. */
  static of(model: Object3D): Desk | undefined {
    const glass = meshOf(model.getObjectByName("screen"));
    return glass && new Desk(model, glass);
  }

  private constructor(model: Object3D, glass: Mesh) {
    this.#desk = model;
    this.#stool = model.getObjectByName("stool");
    this.#under = this.#stool?.position.z ?? 0;
    glass.geometry.computeBoundingBox();
    this.#face = glass.geometry.boundingBox!;
    this.#glow = new Mesh(glass.geometry, new MeshBasicMaterial({ name: "screen_glow", transparent: true, depthWrite: false, blending: AdditiveBlending, polygonOffset: true, polygonOffsetFactor: -1, polygonOffsetUnits: -4 }));
    this.#text = new InstancedMesh(boxes, new MeshBasicMaterial({ name: "screen_text" }), BOXES);
    this.#text.instanceMatrix.setUsage(DynamicDrawUsage);
    for (let i = 0; i < BOXES; i++) this.#text.setColorAt(i, TYPED);
    for (const mesh of [this.#glow, this.#text]) {
      mesh.raycast = still;
      mesh.frustumCulled = false;
    }
    this.#lit.name = "screen_lit";
    this.#lit.visible = false;
    this.#lit.add(this.#glow, this.#text);
    glass.add(this.#lit);
  }

  /** Whether the screen is on, or still going out. */
  get lit(): boolean {
    return this.#lit.visible;
  }

  /**
   * `sitter` is the model of the creature that sits there, if one does, and `night` how dark it is, from 0
   * to 1. Returns whether the stool moved. `atOnce` puts everything in its place without the way there.
   */
  update(sitter: Object3D | undefined, simMillis: number, dt: number, night: number, atOnce: boolean): boolean {
    const goal = sitter ? 1 : 0;
    this.#level = atOnce || !this.#seen ? goal : MathUtils.clamp(goal, this.#level - dt / SECONDS, this.#level + dt / SECONDS);
    this.#seen = true;
    const glass = MathUtils.smoothstep(this.#level, GLASS_FROM, 1);
    this.#lit.visible = glass > 0;
    if (glass > 0) {
      if (sitter && sitter !== this.#sitter) this.#shineOn(sitter);
      this.#show(simMillis / 1000, glass, night);
    } else if (this.#sitter) this.#shineOn(undefined);
    if (!this.#stool) return false;
    const z = this.#under + SITS_OUT * MathUtils.smoothstep(this.#level, 0, STOOL_OUT);
    if (this.#stool.position.z === z) return false;
    this.#stool.position.z = z;
    return true;
  }

  #show(s: number, glass: number, night: number): void {
    // An old tube is never quite still.
    const flicker = 1 + 0.035 * Math.sin(s * 41) + 0.03 * Math.sin(s * 6.7);
    (this.#glow.material as MeshBasicMaterial).color.copy(GLASS).multiplyScalar(glass * flicker);
    const { uFrom, uLight } = this.#light.uniforms;
    (uLight!.value as Color).copy(LIGHT).multiplyScalar(glass * flicker * MathUtils.lerp(BY_DAY, BY_NIGHT, night));
    this.#face.getCenter(uFrom!.value as Vector3).setZ(this.#face.max.z + VOXEL);
    this.#lit.localToWorld(uFrom!.value as Vector3);
    this.#write(s, glass);
  }

  /** Lays out the rows. Each is as long as its number says, and the one that is typed grows. */
  #write(s: number, glass: number): void {
    const { min, max } = this.#face, high = (max.y - min.y) / ROWS, cell = high / 2, wide = max.x - min.x - 2 * cell;
    let rows = rowsAt(s, ROWS), n = 0;
    const newest = rows.at(-1);
    // A row that is done leaves the cursor on an empty one.
    const waits = !newest || newest.share === 1;
    if (waits) rows = rows.slice(-(ROWS - 1));
    const put = (row: number, x: number, w: number, color: Color) => {
      if (w <= 0) return;
      this.#box.position.set(min.x + cell + x + w / 2, max.y - (row + 0.5) * high, max.z + STANDS_OUT);
      this.#box.scale.set(w, high * LETTERS, STANDS_OUT);
      this.#box.updateMatrix();
      this.#text.setMatrixAt(n, this.#box.matrix);
      this.#text.setColorAt(n++, INK.copy(color).multiplyScalar(glass));
    };
    let end = 0;
    rows.forEach(({ key, typed, share }, row) => {
      const words = wordsOf(key, typed, wide / cell);
      const shown = share * words.at(-1)!.to;
      for (const { from, to } of words) put(row, from * cell, (Math.min(to, shown) - from) * cell, typed ? TYPED : WRITTEN);
      end = shown * cell;
    });
    if (!waits) put(rows.length - 1, Math.min(end + cell / 2, wide - cell), cell, TYPED);
    else if (s % BLINK < BLINK / 2) put(rows.length, 0, cell, TYPED);
    this.#text.count = n;
    this.#text.instanceMatrix.needsUpdate = true;
    this.#text.instanceColor!.needsUpdate = true;
  }

  /** Draws the light on the desk and on `sitter`, or on nothing. */
  #shineOn(sitter: Object3D | undefined): void {
    for (const mesh of this.#lights) mesh.removeFromParent();
    this.#lights.length = 0;
    this.#sitter = sitter;
    if (!sitter) return;
    const lit: Mesh[] = [];
    for (const model of [this.#desk, sitter]) model.traverse((o) => {
      if (o instanceof Mesh && o.castShadow && !sways(o)) lit.push(o);
    });
    for (const o of lit) {
      const mesh = new Mesh(o.geometry, this.#light);
      mesh.name = "screen_light";
      mesh.raycast = still;
      o.add(mesh);
      this.#lights.push(mesh);
    }
  }

  dispose(): void {
    this.#shineOn(undefined);
    this.#light.dispose();
    (this.#glow.material as MeshBasicMaterial).dispose();
    (this.#text.material as MeshBasicMaterial).dispose();
    this.#text.dispose();
  }
}

const INK = new Color();

/** The words of a row, in half voxels from its start. A row is never longer than `most`. */
function wordsOf(key: number, typed: boolean, most: number): { from: number; to: number }[] {
  const words: { from: number; to: number }[] = [];
  let from = typed ? 0 : 2 * Math.floor(2 * chance(key, 1));
  for (let i = 0; i < WORDS; i++) {
    const to = Math.min(most - 1.5, from + 1.5 + Math.floor(4 * chance(key, i + 2)));
    if (to - from < 1) break;
    words.push({ from, to });
    from = to + 1;
    if (i === 1 && chance(key, 9) < 0.4) break;
  }
  return words;
}

/** What sways in the wind is not where its corners say (materials.ts). */
function sways({ geometry }: Mesh): boolean {
  const fx = geometry.getAttribute("_fx");
  for (let i = 0; i < (fx?.count ?? 0); i++) if (fx!.getX(i) > 0) return true;
  return false;
}

function meshOf(node: Object3D | undefined): Mesh | undefined {
  let mesh: Mesh | undefined;
  node?.traverse((o) => { if (o instanceof Mesh) mesh ??= o; });
  return mesh;
}
