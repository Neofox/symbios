import { hash3 } from "../voxel/grid.ts";

/**
 * When lightning strikes and stars fall, and where. All of it follows from the world's time and a fixed
 * hash, so two viewers see the same strike, and whoever comes late sees what is there then. Whether it
 * thunders at all, or stars fall, is for the world to say (phenomena.ts).
 */

const TAU = Math.PI * 2;

/** Lightning has slots of this length, with one flash in most of them. */
const FLASH_SLOT = 11_000;
/** How late in its slot a flash may come. So two are never nearer than the difference: six seconds. */
const FLASH_LATE = 5_000;
export const FLASH_APART = FLASH_SLOT - FLASH_LATE;
const FLASHES = 0.85, BOLTS = 0.5;
/** A flash is seen for this long, in milliseconds. */
export const FLASH_LIFE = 1_500;
/** Metres a second. */
const SOUND = 340;
/** The farthest lightning, in metres from the middle of the island. */
const FARTHEST = 3_200;

/** One flash of lightning. */
export interface Strike {
  readonly key: number;
  /** When it flashes, in the world's milliseconds. */
  readonly at: number;
  /** A bolt that comes down to the sea, or else a light inside the clouds. */
  readonly bolt: boolean;
  /** Metres from the middle of the island: x is east and z is south. */
  readonly x: number;
  readonly z: number;
  readonly distance: number;
  /** When its thunder is heard on the island, in the world's milliseconds. */
  readonly heard: number;
}

function strikeIn(slot: number): Strike | undefined {
  const roll = (of: number) => hash3(slot, of, Math.floor(slot / 2 ** 31), 41);
  if (roll(0) >= FLASHES) return undefined;
  const bolt = roll(1) < BOLTS;
  // Bolts keep to the sea around the island. Most of them stand in the north, where most views look.
  const spread = (roll(2) - 0.5) * (roll(3) < 0.7 ? 0.5 : 1);
  const azimuth = -0.09 * TAU + spread * TAU;
  const distance = bolt ? 175 + 550 * roll(4) ** 1.6 : 500 + (FARTHEST - 500) * roll(4) ** 1.3;
  const at = slot * FLASH_SLOT + roll(5) * FLASH_LATE;
  return { key: slot, at, bolt, x: Math.sin(azimuth) * distance, z: -Math.cos(azimuth) * distance, distance, heard: at + (distance / SOUND) * 1000 };
}

/** The flash that is seen at a moment, if there is one. There are never two. */
export function strikeAt(simMillis: number): Strike | undefined {
  const s = strikeIn(Math.floor(simMillis / FLASH_SLOT));
  return s && simMillis >= s.at && simMillis < s.at + FLASH_LIFE ? s : undefined;
}

/** The lightning whose thunder reaches the island after `from` and until `to`. */
export function thunderBetween(from: number, to: number): Strike[] {
  const out: Strike[] = [];
  for (let slot = Math.floor((from - (FARTHEST / SOUND) * 1000 - FLASH_LATE) / FLASH_SLOT); slot * FLASH_SLOT <= to; slot++) {
    const s = strikeIn(slot);
    if (s && s.heard > from && s.heard <= to) out.push(s);
  }
  return out;
}

/** How bright a flash is `age` milliseconds after it began, 0 to 1: one soft swell that dies away, and never a flicker. */
export function flashShape(age: number): number {
  if (age <= 0 || age >= FLASH_LIFE) return 0;
  const rise = Math.min(1, age / 130), fall = Math.max(0, age - 130) / 1000;
  return rise * rise * (3 - 2 * rise) * Math.exp(-3.4 * fall) * (1 - age / FLASH_LIFE);
}

/** The sky is cut into this many parts, and in each of them stars fall for themselves. A view shows a little more than one. */
const SECTORS = 8;
const STAR_SLOT = 13_000;
const STARS = 0.6;
/** Every star is gone after this, its trail too. */
const STAR_LIFE = 2_600;
/** More than this never fall at once, or are left out. */
export const MOST_METEORS = 6;

/** A falling star: a straight way over the sky, from one direction to another. */
export interface Meteor {
  readonly key: number;
  readonly at: number;
  /** Milliseconds from the first light to the last of its head. */
  readonly lasts: number;
  /** How long its trail glows on, in milliseconds. */
  readonly trail: number;
  /** 0 to 1. Most are faint. */
  readonly bright: number;
  /** Unit vectors from the eye. */
  readonly from: readonly [number, number, number];
  readonly to: readonly [number, number, number];
}

const toward = (azimuth: number, height: number): [number, number, number] =>
  [Math.sin(azimuth) * Math.cos(height), Math.sin(height), -Math.cos(azimuth) * Math.cos(height)];

function meteorIn(slot: number, sector: number): Meteor | undefined {
  const roll = (of: number) => hash3(slot, sector, of, 67);
  if (roll(0) >= STARS) return undefined;
  const bright = 0.25 + 0.75 * roll(1) ** 2.5;
  const lasts = 380 + 520 * roll(2) + 300 * bright;
  const at = slot * STAR_SLOT + ((sector * 5) % SECTORS) * (STAR_SLOT / SECTORS) + roll(3) * (STAR_SLOT - STAR_LIFE);
  // Low in the sky, where a camera that also shows the island can see it, and mostly downward.
  const azimuth = ((sector + roll(4)) / SECTORS) * TAU, height = 0.12 + 0.62 * roll(5) ** 1.4;
  const way = (roll(6) - 0.5) * 2.6, long = (0.1 + 0.2 * roll(7)) * (0.7 + 0.6 * bright);
  const lower = Math.max(0.04, height - Math.cos(way) * long);
  return { key: slot * SECTORS + sector, at, lasts, trail: 250 + 1150 * bright ** 2, bright, from: toward(azimuth, height), to: toward(azimuth + (Math.sin(way) * long) / Math.cos(height), lower) };
}

/** The stars that fall at a moment. */
export function meteorsAt(simMillis: number): Meteor[] {
  const out: Meteor[] = [];
  for (let sector = 0; sector < SECTORS; sector++) {
    const slot = Math.floor((simMillis - ((sector * 5) % SECTORS) * (STAR_SLOT / SECTORS)) / STAR_SLOT);
    const m = meteorIn(slot, sector);
    if (m && simMillis >= m.at && simMillis < m.at + m.lasts + m.trail && out.length < MOST_METEORS) out.push(m);
  }
  return out;
}
