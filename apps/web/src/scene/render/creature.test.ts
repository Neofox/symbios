import type { Activity } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import { clipForActivity, liesDown } from "./creature.ts";

const performing = (kind: Activity["kind"]): Activity => ({ commandId: "cmd_00000000000000000000000001", kind, phase: "perform", startedTick: 10, progress: 0.5 });

describe("clipForActivity", () => {
  it("dig, build_block, clear and pick_up play the work clip", () => {
    for (const kind of ["dig", "build_block", "clear", "pick_up"] as const) {
      expect(clipForActivity(performing(kind), 0, false), kind).toBe("work");
      // Walking to the block still walks, and a held approach idles.
      expect(clipForActivity(performing(kind), 1, false), kind).toBe("walk");
      expect(clipForActivity({ ...performing(kind), phase: "approach" }, 0, false), kind).toBe("idle");
    }
  });
});

describe("liesDown", () => {
  it("is the sleeping pose, from the creature's state or its performing sleep, and no other", () => {
    expect(liesDown(true, undefined)).toBe(true);
    expect(liesDown(false, performing("sleep"))).toBe(true);
    expect(liesDown(false, { ...performing("sleep"), phase: "approach" })).toBe(false);
    // Resting sits up, with its head at almost its standing height.
    expect(liesDown(false, performing("rest"))).toBe(false);
    expect(liesDown(false, undefined)).toBe(false);
    expect(liesDown(undefined, undefined)).toBe(false);
  });
});
