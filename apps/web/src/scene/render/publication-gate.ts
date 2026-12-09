import type { BlockStore } from "../blocks/store.ts";
import type { BlockPublication } from "../blocks/sync.ts";

/**
 * Which block publications the scene may draw (plan 3 review B-M1). The scene validates a baseline
 * or reload before it draws it, and keeps its old world when that fails. An edit applies to its
 * `previous` store, so an edit of a store the scene refused would draw the refused world.
 *
 * - A baseline or reload is always admitted: it replaces everything, so it retries the scene.
 * - An edit is admitted only when its `previous` is the store the scene last accepted.
 * - `accepted` records what the scene now draws; `rejected` forgets it, so no edit is admitted
 *   until a baseline or reload is accepted.
 */
export class PublicationGate {
  #accepted: BlockStore | undefined;

  admit(pub: BlockPublication): boolean {
    if (pub.kind !== "edit") return true;
    return this.#accepted !== undefined && pub.previous === this.#accepted;
  }

  accepted(pub: BlockPublication): void {
    this.#accepted = pub.store;
  }

  rejected(): void {
    this.#accepted = undefined;
  }
}
