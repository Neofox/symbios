// Persistent scenery ids (ADR 0012). The ledger assets/source/terrain/scenery-ids.json maps each
// prop key ever exported, `<assetId>@<x>,<z>` with the exported x and z in metres (on the 1/16 m
// grid), to its id number. A known key keeps its number; a new key takes `next`. A key that is no
// longer exported stays in the ledger, retired, so its number is never given to another key.
//
// A prop that moves is a new key: it gets a new id, and its old key is retired.

/** What keys a prop in the ledger. */
export interface PropKey {
  assetId: string;
  x: number;
  z: number;
}

export interface SceneryLedger {
  /** The number the next new key takes; above every number ever issued. */
  next: number;
  /** By prop key, its id number. */
  ids: Record<string, number>;
}

/** The scenery id of id number n (ADR 0012). */
export function sceneryId(n: number): string {
  if (!Number.isInteger(n) || n < 1 || n > 999_999) throw new Error(`scenery ids: no scenery id for number ${n}`);
  return `scn_${String(n).padStart(6, "0")}`;
}

function sceneryKey(p: PropKey): string {
  return `${p.assetId}@${p.x},${p.z}`;
}

/**
 * The scenery id of each prop, in input order, and the ledger after this export. The ledger passed
 * in is not changed. Two props with one key are refused.
 */
export function assignSceneryIds(props: readonly PropKey[], ledger: SceneryLedger): { ids: string[]; ledger: SceneryLedger } {
  checkLedger(ledger);
  const ids: Record<string, number> = { ...ledger.ids };
  let next = ledger.next;
  const seen = new Set<string>();
  const out = props.map((p) => {
    const key = sceneryKey(p);
    if (seen.has(key)) throw new Error(`scenery ids: two props are ${key}`);
    seen.add(key);
    if (!Object.hasOwn(ids, key)) ids[key] = next++;
    return sceneryId(ids[key]!);
  });
  return { ids: out, ledger: { next, ids } };
}

/** Reads a ledger file, and refuses one that could issue a number twice. */
export function parseSceneryLedger(text: string): SceneryLedger {
  const ledger = JSON.parse(text) as SceneryLedger;
  checkLedger(ledger);
  return ledger;
}

/** The ledger file's text: `ids` in number order, which is export order, so a re-export appends. */
export function formatSceneryLedger(ledger: SceneryLedger): string {
  checkLedger(ledger);
  const ids = Object.fromEntries(Object.entries(ledger.ids).sort((a, b) => a[1] - b[1]));
  return `${JSON.stringify({ next: ledger.next, ids }, null, 2)}\n`;
}

/** Every number is a distinct whole number from 1 to below `next`. */
function checkLedger(ledger: SceneryLedger): void {
  if (typeof ledger !== "object" || ledger === null || !Number.isInteger(ledger.next) || ledger.next < 1) {
    throw new Error("scenery ids: a ledger needs a whole number next, from 1");
  }
  if (typeof ledger.ids !== "object" || ledger.ids === null || Array.isArray(ledger.ids)) throw new Error("scenery ids: a ledger needs an ids object");
  const holder = new Map<number, string>();
  for (const [key, n] of Object.entries(ledger.ids)) {
    if (!Number.isInteger(n) || n < 1 || n >= ledger.next) throw new Error(`scenery ids: ${key} holds ${n}, not a number from 1 to below next ${ledger.next}`);
    const other = holder.get(n);
    if (other !== undefined) throw new Error(`scenery ids: ${other} and ${key} both hold ${n}`);
    holder.set(n, key);
  }
}
