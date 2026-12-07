import { schemaDocuments, schemaLocations } from "@symbios/contracts";

/** Annotation keywords removed before sending a schema to the provider. */
const STRIPPED = new Set(["$schema", "$id", "title", "$comment"]);

/**
 * Keywords this adapter is allowed to send in a strict Structured Outputs
 * schema. Kept deliberately smaller than the provider's supported list; the
 * test suite fails if the canonical draft schema uses anything else.
 */
export const STRICT_KEYWORDS: ReadonlySet<string> = new Set([
  "type",
  "properties",
  "required",
  "additionalProperties",
  "items",
  "enum",
  "anyOf",
  "$ref",
  "$defs",
  "description",
  "minimum",
  "maximum",
  "pattern",
  "maxItems",
]);

/** Keys whose values are name -> subschema maps rather than keywords. */
const NAME_MAPS = new Set(["properties", "$defs"]);

function sanitize(node: unknown): unknown {
  if (Array.isArray(node)) return node.map(sanitize);
  if (node === null || typeof node !== "object") return node;
  const out: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(node)) {
    if (STRIPPED.has(key)) continue;
    if (NAME_MAPS.has(key) && value !== null && typeof value === "object") {
      out[key] = Object.fromEntries(Object.entries(value).map(([name, sub]) => [name, sanitize(sub)]));
    } else {
      out[key] = sanitize(value);
    }
  }
  return out;
}

let cached: Record<string, unknown> | undefined;

/**
 * The canonical DecisionDraft schema (contracts/v1/decision-draft.schema.json)
 * with annotation keywords removed. Local "#/$defs/..." references are kept.
 */
export function strictDraftSchema(): Record<string, unknown> {
  if (cached === undefined) {
    const doc = schemaDocuments[schemaLocations.DecisionDraft];
    if (doc === undefined) throw new Error("DecisionDraft schema missing from @symbios/contracts");
    cached = sanitize(doc) as Record<string, unknown>;
  }
  return cached;
}

/** Every keyword used anywhere in a schema (excluding property/$defs names). */
export function keywordsOf(node: unknown, acc: Set<string> = new Set()): Set<string> {
  if (Array.isArray(node)) {
    for (const n of node) keywordsOf(n, acc);
  } else if (node !== null && typeof node === "object") {
    for (const [key, value] of Object.entries(node)) {
      acc.add(key);
      if (NAME_MAPS.has(key) && value !== null && typeof value === "object") {
        for (const sub of Object.values(value)) keywordsOf(sub, acc);
      } else if (key !== "enum" && key !== "required") {
        keywordsOf(value, acc);
      }
    }
  }
  return acc;
}
