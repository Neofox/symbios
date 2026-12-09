import { timed } from "../timing.ts";

/** The terrain as readiness sees it: BlockTerrain meshes its pending chunks a budget at a time. */
export interface ProgressiveTerrain {
  readonly ready: boolean;
  process(budgetMillis: number): boolean;
}

/**
 * The generation bookkeeping behind IslandScene.ready. Every baseline or reload begins a
 * generation. It is drawn once the terrain has caught up with it and its props and scatter are
 * built. No Three.js, so the rules are tested in Node.
 */
export class Readiness {
  #generation = 0;
  /** The generation whose terrain is drawn. */
  #terrainDrawn = -1;
  /** The generation whose props and scatter are drawn. */
  #staticDrawn = -1;

  /** A baseline or reload: returns the new generation. */
  begin(): number {
    return ++this.#generation;
  }

  /** Whether `generation` is still current; async builds of an older one are dropped. */
  current(generation: number): boolean {
    return generation === this.#generation;
  }

  /** The props and scatter of `generation` are built and drawn. */
  staticBuilt(generation: number): void {
    this.#staticDrawn = generation;
  }

  /**
   * One frame of terrain work: meshes for the build budget until the generation's terrain is
   * drawn, then for the edit budget. Returns whether the terrain was processed.
   */
  terrainFrame(terrain: ProgressiveTerrain | undefined, hasGround: boolean, budgets: { readonly build: number; readonly edit: number }): boolean {
    let processed = false;
    if (terrain !== undefined && !terrain.ready) {
      const budget = this.#terrainDrawn === this.#generation ? budgets.edit : budgets.build;
      timed("terrain mesh", () => terrain.process(budget));
      processed = true;
    }
    // Outside the branch: a reload that changed no chunk queues no terrain work at all.
    if (terrain?.ready === true && hasGround) this.#terrainDrawn = this.#generation;
    return processed;
  }

  /** The current generation's terrain, props and scatter are all drawn. */
  get drawn(): boolean {
    return this.#terrainDrawn === this.#generation && this.#staticDrawn === this.#generation;
  }
}
