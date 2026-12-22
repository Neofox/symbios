import { Group } from "three";
import { expect, it } from "vitest";
import { lampStrength, staticLamps } from "./lamplight.ts";

it("finds every placed lantern at its transformed anchor, out until the sun sets", () => {
  const scene = new Group();
  const post = new Group();
  const bulb = new Group();
  bulb.name = "lantern_light";
  bulb.userData.symbios = { light: { color: "#ffd37c", intensity: 2.5, distance: 6.5 } };
  bulb.position.set(1, 2, 3);
  post.add(bulb);
  post.position.x = 5;
  const neighbor = post.clone();
  neighbor.position.x = -2;
  scene.add(post, neighbor);
  const lamps = staticLamps(scene);
  expect(lamps.map(({ anchor }) => anchor.getWorldPosition(anchor.position.clone()).toArray())).toEqual([[6, 2, 3], [-1, 2, 3]]);
  expect(lamps.map(({ intensity, distance, strength }) => [intensity, distance, strength])).toEqual([[2.5, 6.5, 0], [2.5, 6.5, 0]]);
  expect(lampStrength(.3)).toBe(0);
  expect(lampStrength(.14)).toBeGreaterThan(0);
  expect(lampStrength(0)).toBeGreaterThan(lampStrength(.14));
  expect(lampStrength(-.1)).toBe(1);
});
