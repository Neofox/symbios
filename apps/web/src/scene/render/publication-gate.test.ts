import { describe, expect, it } from "vitest";
import { BlockStore } from "../blocks/store.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { tinyRules, tinyWorld } from "../blocks/test-authority.ts";
import { PublicationGate } from "./publication-gate.ts";

/** A distinct verified store; the gate compares stores by identity. */
const store = (): BlockStore => BlockStore.fromFull(tinyWorld(), tinyRules());

const pub = (kind: BlockPublication["kind"], next: BlockStore, previous: BlockStore | undefined): BlockPublication => ({
  kind,
  store: next,
  previous,
  changedChunks: [],
  changedBodies: [],
  changedCells: kind === "edit" ? [] : undefined,
  changedScenery: [],
});

describe("PublicationGate (B-M1)", () => {
  it("an edit chained on a rejected baseline is not admitted", () => {
    const gate = new PublicationGate();
    const a = store();
    const first = pub("baseline", a, undefined);
    expect(gate.admit(first)).toBe(true);
    gate.accepted(first);
    // The scene refuses the next baseline (its assets do not fit, say) and keeps drawing `a`.
    const b = store();
    expect(gate.admit(pub("baseline", b, a))).toBe(true);
    gate.rejected();
    expect(gate.admit(pub("edit", store(), b))).toBe(false);
    // The same for a rejected reload.
    const c = store();
    expect(gate.admit(pub("reload", c, b))).toBe(true);
    gate.rejected();
    expect(gate.admit(pub("edit", store(), c))).toBe(false);
    // And for a gate that never accepted anything.
    expect(new PublicationGate().admit(pub("edit", store(), a))).toBe(false);
  });

  it("the next baseline after a rejection is admitted", () => {
    const gate = new PublicationGate();
    const a = store();
    expect(gate.admit(pub("baseline", a, undefined))).toBe(true);
    gate.rejected();
    const b = store();
    const next = pub("baseline", b, a);
    expect(gate.admit(next)).toBe(true);
    gate.accepted(next);
    expect(gate.admit(pub("edit", store(), b))).toBe(true);
    // A reload after a rejection is admitted too.
    gate.rejected();
    const c = store();
    const reload = pub("reload", c, b);
    expect(gate.admit(reload)).toBe(true);
    gate.accepted(reload);
    expect(gate.admit(pub("edit", store(), c))).toBe(true);
  });

  it("an edit whose previous is the accepted store is admitted and advances it", () => {
    const gate = new PublicationGate();
    const a = store();
    gate.accepted(pub("baseline", a, undefined));
    const b = store();
    const e1 = pub("edit", b, a);
    expect(gate.admit(e1)).toBe(true);
    gate.accepted(e1);
    const e2 = pub("edit", store(), b);
    expect(gate.admit(e2)).toBe(true);
    // The store before the accepted edit no longer heads an admissible edit.
    expect(gate.admit(pub("edit", store(), a))).toBe(false);
    gate.accepted(e2);
    // An edit the scene failed to draw stops the chain until a baseline or reload is accepted.
    const e3 = pub("edit", store(), e2.store);
    expect(gate.admit(e3)).toBe(true);
    gate.rejected();
    expect(gate.admit(pub("edit", store(), e3.store))).toBe(false);
    expect(gate.admit(pub("edit", store(), e2.store))).toBe(false);
  });
});
