import { parse } from "@symbios/contracts";
import { expect, it } from "vitest";
import island from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { body, fixture } from "../blocks/test-fixture.ts";
import { surfaceBlocks, waterBodyBlocks } from "./surface.ts";

const world = parse("WorldManifest", island);
const at = { x: 4, y: 3, z: 5 };

it("explains the selected material, what digging yields and the matching tool without inferring ownership", () => {
  const { ground } = fixture(set => {
    set(4, 3, 5, "grass");
    set(3, 3, 5, "plank");
    set(4, 0, 5, "bedrock");
  }, []);
  const [grass, details] = surfaceBlocks(at, world, ground)!;
  for (const word of ["Grass", "Dirt", "Spade"]) expect(grass!.html).toContain(word);
  expect(grass!.html).not.toContain("4, 3, 5");
  expect(details!.html).toContain("4, 3, 5");
  const plank = surfaceBlocks({ ...at, x: 3 }, world, ground)![0]!.html;
  expect(plank).toContain("Plank");
  expect(plank).toContain("Building");
  expect(plank).toContain("Recipe for 4");
  expect(plank.match(/Plank/g)).toHaveLength(1);
  expect(plank).not.toContain("Pip");
  const rock = surfaceBlocks({ ...at, y: 0 }, world, ground)![0]!.html;
  expect(rock).toContain("Bedrock");
  expect(rock).not.toContain("Yields");
  expect(surfaceBlocks({ ...at, y: 4 }, world, ground)).toBeUndefined();
  expect(surfaceBlocks({ ...at, y: -1 }, world, ground)).toBeUndefined();
  expect(surfaceBlocks("sea", world, ground)).toBeUndefined();
});

it("reads liquid contact, local depth, ice and open holes from the current block publication", () => {
  const lake = body("wb_pond", at, 0);
  const pool = (ice = false, open = false) => fixture(set => {
    set(3, 3, 5, "grass");
    set(4, 3, 5, "water");
  }, [{ ...lake, ...(ice ? { frozen: true, ...(open ? { holes: [at] } : {}) } : {}) }]).ground;
  const ground = pool();
  expect(surfaceBlocks({ ...at, x: 3 }, world, ground)![0]!.html).toContain("Wet");
  const pad = waterBodyBlocks("wb_pond", world, ground)![0]!.html;
  expect(pad).toContain("Too little water");
  expect(pad).not.toContain("Depth");
  expect(waterBodyBlocks("wb_missing", world, ground)).toBeUndefined();
  const pond = surfaceBlocks(at, world, ground)![0]!.html;
  for (const word of ["Pond", "0.5 m", "Too little water"]) expect(pond).toContain(word);
  expect(surfaceBlocks(at, world, pool(true))![0]!.html).toContain("Break the ice");
  expect(surfaceBlocks(at, world, pool(true, true))![0]!.html).toContain("Open hole");
});

it("shows depth only over real sea cells and leaves the horizon free of invented coordinates", () => {
  const { ground } = fixture(set => {
    set(4, 2, 5, "water");
    set(4, 3, 5, "water");
  }, [body("wb_sea", { ...at, y: 2 }, 0, "sea")]);
  expect(surfaceBlocks(at, world, ground)![0]!.html).toContain("1 m");
  const far = surfaceBlocks("sea", world, ground)!.map(b => b.html).join("");
  expect(far).toContain("Sea");
  expect(far).toContain("Fishing rod");
  expect(far).not.toMatch(/Depth|Cell/);
});
