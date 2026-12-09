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

const message = (e: unknown): string => (e instanceof Error ? e.message : String(e));

/** What the scene does with the publications the feed lets through. */
export interface PublicationTarget {
  /** Checks that the scene can draw a baseline or reload's world (its assets); throws if not. */
  check(pub: BlockPublication): void;
  /** Draws an admitted publication; throws when the scene could not draw it. */
  draw(pub: BlockPublication): void;
  /** Asks the sync for one full download. */
  reload(): void;
  /** Reports one rejection; the scene shows it until a publication is drawn. */
  rejected(detail: string, error?: unknown): void;
}

/**
 * A reload's or baseline's publication redrawn whole: a reload's diff is taken against the sync's
 * last store, which is not what the scene drew after a rejection.
 */
function asBaseline(pub: BlockPublication): BlockPublication {
  const s = pub.store;
  const bodies = new Set([...(pub.previous?.water ?? []), ...s.water].map((b) => b.id));
  return {
    kind: "baseline",
    store: s,
    previous: pub.previous,
    changedChunks: Array.from({ length: s.chunkCount }, (_, i) => i),
    changedBodies: [...bodies].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0)),
    changedCells: undefined,
    changedScenery: s.clearedScenery(),
  };
}

/**
 * The scene's side of the block publications (B-M1 and its recovery). Every publication passes
 * the gate; what the scene rejects is reported once, and a failed edit recovers through one
 * reload.
 *
 * - A rejected edit, or the first edit ignored after a rejection, asks the sync for one reload.
 *   No more is asked until an edit is drawn again, or a baseline or reload the feed did not ask
 *   for is drawn: the next baseline or reload is taken as the answer to the request and does not
 *   restore it. So a scene that cannot draw edits, or the reload, holds with its error shown
 *   instead of reloading after every edit.
 * - A world whose assets do not fit (`check` throws) is never reloaded: every reload would fail
 *   the same way. The scene holds until another baseline or reload is drawn.
 * - After a rejection, a reload is drawn whole, as a baseline, because its diff is against the
 *   sync's last store, not against what the scene drew.
 * - Edits ignored after a rejection are not reported again.
 */
export class PublicationFeed {
  readonly #gate = new PublicationGate();
  readonly #target: PublicationTarget;
  /** The scene refused a publication and has drawn none since; "assets" never reloads. */
  #refused: "assets" | "draw" | undefined;
  /** A reload was asked for, and no edit (nor an unrequested baseline or reload) was drawn since. */
  #reloaded = false;
  /** The reload asked for has not answered: the next baseline or reload is taken as its answer. */
  #awaiting = false;

  constructor(target: PublicationTarget) {
    this.#target = target;
  }

  receive(pub: BlockPublication): void {
    if (!this.#gate.admit(pub)) {
      if (this.#refused === undefined) {
        // An edit that follows nothing the scene drew, with no rejection before it.
        this.#refused = "draw";
        this.#target.rejected(`ignored the edit at event ${pub.store.eventCursor}: it follows a store the scene did not accept`);
      }
      if (this.#refused === "draw") this.#reload();
      return;
    }
    const drawn = pub.kind === "reload" && this.#refused !== undefined ? asBaseline(pub) : pub;
    const fresh = drawn.kind !== "edit";
    // A baseline or reload answers the outstanding request, if any, whether it is drawn or not.
    const requested = fresh && this.#awaiting;
    if (fresh) {
      this.#awaiting = false;
      try {
        this.#target.check(drawn);
      } catch (e) {
        this.#refuse("assets", e);
        return;
      }
    }
    try {
      this.#target.draw(drawn);
    } catch (e) {
      this.#refuse("draw", e);
      if (pub.kind === "edit") this.#reload();
      return;
    }
    this.#gate.accepted(drawn);
    this.#refused = undefined;
    // An edit drawn, or a world the feed did not ask for drawn cleanly, allows the next reload.
    if (!requested) this.#reloaded = false;
  }

  #refuse(why: "assets" | "draw", error: unknown): void {
    this.#gate.rejected();
    this.#refused = why;
    this.#target.rejected(message(error), error);
  }

  #reload(): void {
    if (this.#reloaded) return;
    this.#reloaded = true;
    this.#awaiting = true;
    this.#target.reload();
  }
}
