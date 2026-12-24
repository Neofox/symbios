import { type Environment, type Phenomenon, PhenomenonValues } from "@symbios/contracts";
import { type DataTexture, Group, MathUtils, type Mesh, Vector4, type WebGLRenderer } from "three";
import type { Ground } from "../blocks/ground.ts";
import { airUniforms, mistFloorTexture } from "./air.ts";
import { auroraUniforms, lightsPulse, NorthernLights } from "./aurora.ts";
import type { CameraRig } from "./camera.ts";
import type { LightingState, RGB } from "./daylight.ts";
import { flashShape, meteorsAt, type Strike, strikeAt, thunderBetween } from "./sky-events.ts";
import { Bolt, FallingStars, type Picture } from "./sky-sparks.ts";

/**
 * What the sky shows that is worth looking up at: thunder, fog, a rainbow, falling stars and northern
 * lights. The world says what is there (`phenomena` of its environment), and only that is drawn. Each
 * comes and goes within a few seconds. What moves is a pure function of the world's time, so it is the
 * same for everybody and stands still with a paused lab.
 *
 * Without any of them nothing is drawn, made or worked out, and the shaders skip their part.
 */

/** Seconds in which one comes or goes. */
const EASE: Record<Phenomenon, number> = { thunder: 6, fog: 9, rainbow: 8, shooting_stars: 4, northern_lights: 10 };
/** Playing faster than this many times the world's own pace, lightning would flicker and stars would rain. By the second they are gone. */
const FAST = [1.6, 3] as const;
/** Seconds of watching between two flashes, however fast the world plays or somebody seeks. */
const FLASH_REST = 4;
/** By then the last thunder has reached the island, in milliseconds. */
const THUNDER_LATE = 10_000;
const NONE: readonly never[] = [];
/** What a flash is to somebody who asked for less motion: a slow glow in the clouds, this bright. */
const CALM_FLASH = 0.3;
/** Mist per metre when it is all there, about how deep it lies, and how much of it may be before what the camera looks at. */
const MIST = { most: 0.19, deep: 3.5, before: 0.55 } as const;

/** What the sky's own shader needs besides the air and the lights. */
export const stormUniforms = {
  /** The way to a flash, and how bright it is now. */
  uFlash: { value: new Vector4(0, 1, 0, 0) },
  uStorm: { value: 0 },
};

const mix = (a: RGB, b: RGB, t: number): RGB => [MathUtils.lerp(a[0], b[0], t), MathUtils.lerp(a[1], b[1], t), MathUtils.lerp(a[2], b[2], t)];
const level = (c: RGB, by: number): RGB => [c[0] * by, c[1] * by, c[2] * by];
const smooth = (t: number) => t * t * (3 - 2 * t);
const FLASH: RGB = [0.8, 0.85, 1];
const LIGHTS: RGB = [0.24, 0.95, 0.55];

export interface Moment {
  /** The world's time that is drawn. */
  readonly simMillis: number;
  /** Seconds of watching since the last frame; 0 while the scene is paused. */
  readonly seconds: number;
  /** The moment was reached by a jump: what it shows is there at once. */
  readonly jumped: boolean;
  readonly env: Environment | undefined;
}

export class Phenomena {
  readonly group = new Group();
  /** How much of each is there, 0 to 1. */
  readonly shown: Record<Phenomenon, number> = { thunder: 0, fog: 0, rainbow: 0, shooting_stars: 0, northern_lights: 0 };
  readonly #lights = new NorthernLights();
  readonly #bolt = new Bolt();
  readonly #stars = new FallingStars();
  readonly #calm: () => boolean;
  #mistFloor: DataTexture | undefined;
  #mistGround: Ground["store"] | undefined;
  /** The lightning whose thunder begins with this frame. */
  rolls: readonly Strike[] = NONE;
  /** When it last thundered, in the world's time. */
  #stormed = -Infinity;
  /** Where it flashed last, as `toward` tells it, and where the sun is. */
  #struck: number | undefined;
  #sun: LightingState["sunDir"] = [0, 1, 0];
  #sim = 0;
  /** How many times faster than watched the world plays, eased. */
  #pace = 1;
  #watched = 0;
  /** The flash that is shown, and when it began on the watcher's clock. */
  #flash: { readonly key: number; readonly since: number } | undefined;

  /** `calm` tells whether somebody asked for less motion. */
  constructor(calm?: () => boolean) {
    const asked = calm ? undefined : globalThis.matchMedia?.("(prefers-reduced-motion:reduce)");
    this.#calm = calm ?? (() => asked?.matches ?? false);
    this.group.name = "phenomena";
  }

  /** Whether there is anything to draw now. */
  get any(): boolean {
    return PhenomenonValues.some((p) => this.shown[p] > 0);
  }

  /** Where in the sky it is now, in radians from north toward the east. Falling stars are everywhere. */
  get toward(): number | undefined {
    if (this.shown.rainbow > 0) {
      const [x, height, z] = this.#sun, middle = Math.atan2(-x, z);
      // Under a low sun the bow is too tall to see whole, so it looks at the leg that stands more in the north.
      return middle - Math.sign(middle) * 0.55 * (1 - MathUtils.smoothstep(height, 0.15, 0.4));
    }
    if (this.shown.northern_lights > 0) return 0;
    return this.shown.thunder > 0 ? this.#struck : undefined;
  }

  /** Whether it plays too fast for lightning and falling stars. */
  get #still(): number {
    return 1 - MathUtils.smoothstep(this.#pace, FAST[0], FAST[1]);
  }

  /**
   * Moves on to a moment of the world and draws what it has. `light` is the light without any of it, and
   * what comes back is the light with it: the same object when there is nothing.
   */
  update(moment: Moment, light: LightingState, rig: CameraRig, ground: Ground | undefined, picture: Picture, renderer?: WebGLRenderer): LightingState {
    const { simMillis, seconds, jumped, env } = moment;
    const before = this.#sim, moved = (simMillis - before) / 1000;
    this.#sim = simMillis;
    this.#watched += seconds;
    if (jumped) this.#pace = 1;
    else if (seconds > 0) this.#pace += (Math.max(0, moved) / seconds - this.#pace) * (1 - Math.exp(-3 * seconds));
    for (const p of PhenomenonValues) {
      const there = env?.phenomena?.includes(p) ? 1 : 0, now = this.shown[p];
      this.shown[p] = jumped ? there : now + MathUtils.clamp(there - now, -seconds / EASE[p], seconds / EASE[p]);
    }
    this.#sun = light.sunDir;
    const { shown } = this, flat = !rig.cur.perspective;
    const storm = smooth(shown.thunder);
    if (storm > 0) this.#stormed = simMillis;
    else if (jumped) this.#stormed = -Infinity;
    // Thunder is late, so the last of it comes after the storm. A jump or a fast lab has none.
    this.rolls = !jumped && moved > 0 && moved < 1 && this.#still > 0.5 && simMillis - this.#stormed < THUNDER_LATE ? thunderBetween(before, simMillis).filter((s) => s.at <= this.#stormed) : NONE;
    if (storm > 0) this.#add(this.#bolt.make(), rig, renderer);
    else this.#bolt.dispose();
    const flash = this.#lightning(simMillis, storm, rig, ground, flat, picture);
    if (shown.shooting_stars > 0) this.#add(this.#stars.make(), rig, renderer);
    else this.#stars.dispose();
    this.#stars.update(shown.shooting_stars > 0 && !flat && this.#still > 0 ? meteorsAt(simMillis) : NONE, simMillis, shown.shooting_stars * this.#still, picture);
    const lights = smooth(shown.northern_lights);
    this.#lights.update(renderer, simMillis, lights);
    // In the map view a bow would be a mark on the glass.
    airUniforms.uBow.value = flat ? 0 : smooth(shown.rainbow) * MathUtils.smoothstep(light.sunElevation, -0.02, 0.05) * (1 - 0.4 * light.overcast);
    const lit = storm > 0 || lights > 0 ? this.#grade(light, storm, flash, lights * lightsPulse(simMillis)) : light;
    this.#mist(simMillis, smooth(shown.fog), lit, rig, ground);
    if (airUniforms.uBow.value > 0 || airUniforms.uMist.value > 0) airUniforms.uAirSun.value.set(...light.sunDir);
    return lit;
  }

  /** Takes a mesh that was just made. Its shader is made ready beside the frames, before there is anything to see. */
  #add(mesh: Mesh | undefined, rig: CameraRig, renderer: WebGLRenderer | undefined): void {
    if (!mesh) return;
    this.group.add(mesh);
    void renderer?.compileAsync(mesh, rig.active);
  }

  /** Shows the flash of this moment, and tells how bright it is on the ground. */
  #lightning(simMillis: number, storm: number, rig: CameraRig, ground: Ground | undefined, flat: boolean, picture: Picture): number {
    stormUniforms.uStorm.value = storm;
    const strike = storm > 0 ? strikeAt(simMillis) : undefined;
    if (strike && strike.key !== this.#flash?.key && (!this.#flash || this.#watched - this.#flash.since >= FLASH_REST)) this.#flash = { key: strike.key, since: this.#watched };
    const shown = strike && strike.key === this.#flash?.key ? strike : undefined;
    const calm = this.#calm(), age = shown ? simMillis - shown.at : 0;
    // For whoever asked for less motion it swells over half a second, without a bolt or light on the ground.
    const bright = shown ? storm * this.#still * (calm ? CALM_FLASH * Math.sin(Math.PI * Math.min(1, age / 1500)) ** 2 : flashShape(age)) : 0;
    const bolt = shown?.bolt && !calm && !flat ? shown : undefined;
    const sea = (ground?.store.water.find((b) => b.kind === "sea")?.levelMm ?? 0) / 1000;
    this.#bolt.update(bolt, bright, sea, picture);
    if (shown) {
      this.#struck = Math.atan2(shown.x, -shown.z);
      const { x, y, z } = rig.active.position, up = shown.bolt ? 90 : 420;
      const way = [shown.x - x, up - y, shown.z - z] as const, far = Math.hypot(...way);
      stormUniforms.uFlash.value.set(way[0] / far, way[1] / far, way[2] / far, bright * (shown.bolt ? 1 : 0.85));
    } else stormUniforms.uFlash.value.w = 0;
    // The farther it is, the less of it reaches the island.
    return shown && !calm ? bright * (0.45 + 0.55 / (1 + (shown.distance / 900) ** 2)) : 0;
  }

  /** The light under a thunderstorm, in a flash, and under the northern lights. */
  #grade(l: LightingState, storm: number, flash: number, lights: number): LightingState {
    const day = 1 - l.night;
    // A thundercloud is slate, and darker than plain rain.
    const slate = (c: RGB, by: number): RGB => mix(c, mix(level(c, 1 - 0.42 * day), [0.29 * day + c[0] * l.night, 0.34 * day + c[1] * l.night, 0.42 * day + c[2] * l.night], 0.35), storm * by);
    const glow = lights * l.night, under = storm * day;
    return {
      ...l,
      keyColor: mix(l.keyColor, LIGHTS, 0.14 * glow),
      keyIntensity: l.keyIntensity * (1 - 0.35 * under),
      hemiSky: mix(mix(l.hemiSky, FLASH, Math.min(1, flash)), LIGHTS, 0.4 * glow),
      hemiIntensity: l.hemiIntensity * (1 - 0.22 * under) + (0.75 + 0.55 * day) * flash + 0.4 * glow,
      ambientColor: mix(l.ambientColor, FLASH, 0.7 * Math.min(1, flash)),
      ambientIntensity: l.ambientIntensity * (1 - 0.18 * under) + (0.2 + 0.3 * day) * flash,
      skyZenith: slate(l.skyZenith, 1),
      skyHorizon: slate(l.skyHorizon, 1),
      fog: slate(l.fog, 1),
      cloudLit: slate(l.cloudLit, 1),
      cloudShade: slate(l.cloudShade, 1),
      waterLight: l.waterLight.map((c, i) => c * (1 - 0.25 * under) + (0.1 + 0.2 * day) * flash * FLASH[i]! + 0.02 * glow * LIGHTS[i]!) as RGB,
    };
  }

  #mist(simMillis: number, fog: number, l: LightingState, rig: CameraRig, ground: Ground | undefined): void {
    const u = airUniforms;
    if (fog <= 0 || !ground) {
      u.uMist.value = 0;
      if (this.#mistFloor) {
        this.#mistFloor.dispose();
        this.#mistFloor = u.uMistFloor.value = null!;
        this.#mistGround = undefined;
      }
      return;
    }
    // A hole or a wall changes too little to look again. Another world does.
    if (!this.#mistFloor || this.#mistGround?.epoch !== ground.store.epoch) {
      this.#mistFloor?.dispose();
      this.#mistFloor = u.uMistFloor.value = mistFloorTexture(ground);
      this.#mistGround = ground.store;
    }
    // Near the ground it would hide the creature that the camera looks at, so there it is thinner.
    const { distance } = rig, { perspective, pitch } = rig.cur;
    const through = Math.min(distance, MIST.deep / Math.sin(Math.max(0.18, pitch)));
    u.uMist.value = fog * (perspective ? Math.min(MIST.most, MIST.before / through + MIST.most * MathUtils.smoothstep(distance, 18, 90)) : MIST.most);
    const s = simMillis / 1000, wrap = (v: number) => v - Math.floor(v);
    u.uMistDrift.value.set(wrap(-s * 0.0009), wrap(s * 0.0004), wrap(-s * 0.0031), wrap(s * 0.0017));
    // Mist has the sky's own light: rosy at dawn, grey by day, and gold toward a low sun.
    const day = 1 - l.night, pale = mix(l.skyHorizon, l.hemiSky, 0.38), white: RGB = [0.94, 0.95, 0.97];
    u.uMistColor.value.set(...mix(pale, white, 0.34 * day));
    u.uMistGlow.value.set(...mix(mix(pale, l.keyColor, 0.75 * day), white, 0.25 * day));
  }

  dispose(): void {
    this.#lights.dispose();
    this.#bolt.dispose();
    this.#stars.dispose();
    this.#mistFloor?.dispose();
    airUniforms.uMistFloor.value = null;
    for (const u of [airUniforms.uMist, airUniforms.uBow, auroraUniforms.uLights, stormUniforms.uStorm]) u.value = 0;
    stormUniforms.uFlash.value.w = 0;
  }
}
