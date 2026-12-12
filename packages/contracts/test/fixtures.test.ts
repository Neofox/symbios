import { readdirSync, readFileSync } from "node:fs";
import { basename, join } from "node:path";
import { describe, expect, it } from "vitest";
import { validFixtures } from "../src/generated/fixtures.ts";
import { type ContractName, schemaLocations } from "../src/generated/registry.ts";
import { validate } from "../src/validate.ts";

const fixtureRoot = join(import.meta.dirname, "../../../contracts/v1/fixtures");

function fixtureDirs(kind: "valid" | "invalid"): Map<string, string[]> {
  const out = new Map<string, string[]>();
  for (const d of readdirSync(join(fixtureRoot, kind), { withFileTypes: true })) {
    if (!d.isDirectory()) continue;
    const files = readdirSync(join(fixtureRoot, kind, d.name))
      .filter((f) => f.endsWith(".json"))
      .sort()
      .map((f) => join(fixtureRoot, kind, d.name, f));
    out.set(d.name, files);
  }
  return out;
}

function isContract(name: string): name is ContractName {
  return Object.hasOwn(schemaLocations, name);
}

describe("valid fixtures", () => {
  for (const [name, files] of fixtureDirs("valid")) {
    for (const file of files) {
      it(`${name}/${basename(file)} passes schema validation`, () => {
        expect(isContract(name)).toBe(true);
        if (!isContract(name)) return;
        const result = validate(name, JSON.parse(readFileSync(file, "utf8")));
        expect(result.ok ? [] : result.issues).toEqual([]);
      });
    }
  }

  it("typed fixture module matches the JSON files", () => {
    for (const [name, files] of fixtureDirs("valid")) {
      const typed = (validFixtures as Record<string, Record<string, unknown>>)[name];
      expect(typed, name).toBeDefined();
      for (const file of files) {
        expect(typed?.[basename(file, ".json")]).toEqual(JSON.parse(readFileSync(file, "utf8")));
      }
    }
  });
});

describe("invalid fixtures", () => {
  it.each(["climate", "soil"] as const)("requires %s in a lab start", (field) => {
    const start = validFixtures.LabStart.plot;
    if (!start) throw new Error("missing LabStart plot fixture");
    const { [field]: omitted, ...manifest } = start.manifest;
    expect(omitted).toBeDefined();
    expect(validate("LabStart", { ...start, manifest }).ok).toBe(false);
  });

  for (const [name, files] of fixtureDirs("invalid")) {
    for (const file of files) {
      it(`${name}/${basename(file)} is rejected`, () => {
        const fx = JSON.parse(readFileSync(file, "utf8")) as {
          description: string;
          expectPath?: string;
          data: unknown;
        };
        expect(fx.description).toBeTruthy();
        expect(isContract(name)).toBe(true);
        if (!isContract(name)) return;
        const result = validate(name, fx.data);
        expect(result.ok).toBe(false);
        if (!result.ok && fx.expectPath !== undefined) {
          expect(result.issues.map((i) => i.path)).toContain(fx.expectPath);
        }
      });
    }
  }
});
