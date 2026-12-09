import { describe, expect, it } from "vitest";
import { compileLooks } from "../blocks/mesher.ts";
import { islandRules } from "../fixtures/island-export.ts";
import { voxelMaterial } from "./materials.ts";
import { Readiness, type ProgressiveTerrain } from "./readiness.ts";
import { BlockTerrain } from "./terrain-lod.ts";

/** A published terrain with `pending` chunks to mesh, one per process call. */
function terrain(pending = 0): ProgressiveTerrain & { pending: number; budgets: number[] } {
  return {
    pending,
    budgets: [],
    get ready() {
      return this.pending === 0;
    },
    get busy() {
      return this.pending > 0;
    },
    process(budget: number) {
      this.budgets.push(budget);
      if (this.pending > 0) this.pending--;
      return this.ready;
    },
  };
}

const BUDGETS = { build: 12, edit: 4 };

describe("Readiness", () => {
  it("draws a baseline once its terrain is meshed and its props and scatter are built", () => {
    const r = new Readiness();
    const t = terrain(2);
    const g = r.begin();
    expect(r.drawn).toBe(false);
    r.terrainFrame(t, true, BUDGETS);
    expect(r.drawn).toBe(false);
    r.terrainFrame(t, true, BUDGETS);
    expect(r.drawn).toBe(false); // the props and scatter are not built yet
    r.staticBuilt(g);
    expect(r.drawn).toBe(true);
  });

  it("returns to ready after a reload that changed no chunk, so no terrain work is queued", () => {
    const r = new Readiness();
    const t = terrain(1);
    r.staticBuilt(r.begin());
    r.terrainFrame(t, true, BUDGETS);
    expect(r.drawn).toBe(true);

    const reload = r.begin();
    expect(r.drawn).toBe(false);
    r.staticBuilt(reload);
    expect(t.ready).toBe(true); // the reload queued nothing
    r.terrainFrame(t, true, BUDGETS);
    expect(r.drawn).toBe(true);
    expect(t.budgets).toEqual([12]); // no process call for the reload
  });

  it("is not drawn without a ground, or when an older generation's build finishes", () => {
    const r = new Readiness();
    const t = terrain(0);
    const first = r.begin();
    r.terrainFrame(t, false, BUDGETS);
    r.staticBuilt(first);
    expect(r.drawn).toBe(false); // no ground yet

    const second = r.begin();
    expect(r.current(first)).toBe(false);
    expect(r.current(second)).toBe(true);
    r.terrainFrame(t, true, BUDGETS);
    r.staticBuilt(first);
    expect(r.drawn).toBe(false);
    r.staticBuilt(second);
    expect(r.drawn).toBe(true);
  });

  it("meshes with the build budget until the generation's terrain is drawn, then with the edit budget", () => {
    const r = new Readiness();
    const t = terrain(2);
    r.begin();
    r.terrainFrame(t, true, BUDGETS);
    r.terrainFrame(t, true, BUDGETS);
    t.pending = 1; // an edit
    r.terrainFrame(t, true, BUDGETS);
    expect(t.budgets).toEqual([12, 12, 4]);
  });

  it("while no block world is published, does no terrain work, records no measure and keeps the shadow map", () => {
    performance.clearMeasures("symbios:terrain mesh");
    const r = new Readiness();
    r.begin();
    const t = new BlockTerrain(compileLooks(islandRules().materials), voxelMaterial({ fx: false }));
    let processed = 0;
    for (let frame = 0; frame < 100; frame++) if (r.terrainFrame(t, false, BUDGETS)) processed++;
    expect(processed).toBe(0); // the scene invalidates the shadow map only for processed frames
    expect(performance.getEntriesByName("symbios:terrain mesh")).toHaveLength(0);
    expect(r.drawn).toBe(false);
  });
});
