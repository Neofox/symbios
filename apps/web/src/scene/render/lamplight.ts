import { Color, MathUtils, type Object3D } from "three";

/** An asset part's `light` hint (voxel/asset.ts). */
export interface LightHint {
  color: string;
  intensity: number;
  distance: number;
  /**
   * Its light comes from this many metres before the part, under a roof too: a fire's that falls out of the
   * door of a stove. Without it a lamp under a roof lights the room from its middle.
   */
  before?: number;
}

/** A lamp as the world has it, lit or not. Whether and how it is drawn is the LampRig's. */
export interface Lamp {
  /** The part its light comes from. */
  readonly anchor: Object3D;
  readonly color: Color;
  readonly intensity: number;
  /** Metres it reaches. */
  readonly distance: number;
  readonly before: number | undefined;
  /** 0 = out, 1 = burning. */
  strength: number;
}

export function authoredLamp(anchor: Object3D, hint: LightHint): Lamp {
  return { anchor, color: new Color(hint.color), intensity: hint.intensity, distance: hint.distance, before: hint.before, strength: 0 };
}

/** Kept separate from the night sky so the lamps come on during twilight. */
export function lampStrength(sunElevation: number): number {
  return 1 - MathUtils.smoothstep(sunElevation, -0.065, 0.22);
}

/** The lamps among the island's own props. */
export function staticLamps(props: Object3D): Lamp[] {
  const lamps: Lamp[] = [];
  props.traverse((node) => {
    const hint = (node.userData.symbios as { light?: LightHint } | undefined)?.light;
    if (hint) lamps.push(authoredLamp(node, hint));
  });
  return lamps;
}
