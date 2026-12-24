import type { Entity, TradeRules, WorldEvent } from "@symbios/contracts";
import type { CameraView } from "../render/camera.ts";
import type { Pretends } from "./pretend-dog.ts";

// A patch of level sand on the west coast. The bow (+X) points inland, the board faces south.
const BOAT = "ent_pretendboat", CREATURE = "ent_000001";
const position = { x: -107.5, y: 0.5, z: 39.25 };
export const beach: CameraView = { target: [-107, 1.55, position.z], yaw: 0.38, pitch: 0.32, height: 5, perspective: true };

/** Over a recording on the development server only. A still view, or one landing and two deliveries every 24 seconds. */
export function pretendBoat(wanted: string | null, rules: TradeRules | undefined): Pretends | undefined {
  const order = rules?.orders.find((o) => o.gives.some((g) => g.itemType === "furniture.kite"));
  if (!rules || !order || (wanted !== "landed" && wanted !== "visit")) return undefined;
  const { assetId, label } = rules, { words, wants, gives } = order, transform = { position, yaw: 0 };
  let began: number | undefined, last = -1, seq = 9_600_000;
  return (store, place) => {
    if (!store.entities.size) return undefined;
    began ??= store.simMillis;
    const t = ((store.simMillis - began) / 1000) % 24;
    const stage = wanted === "landed" ? 1 : t < 2 ? 0 : t < 9 ? 1 : t < 13 ? 2 : t < 18 ? 3 : 4;
    const trade = { words, wants: wants.slice(Math.max(0, stage - 1)), gives };
    if (stage === 0 || stage === 4) store.entities.delete(BOAT);
    else store.entities.set(BOAT, { id: BOAT, assetId, label, transform, kind: "structure", affordances: ["inspect", "put_in"], trade });
    if (stage !== last && last >= 0 && stage !== 0) {
      const payload: WorldEvent["payload"] = stage === 1 ? { type: "entity_created", entityId: BOAT, assetId, transform, kind: "structure" }
        : stage === 4 ? { type: "entity_removed", entityId: BOAT, reason: "sailed_away" }
        : { type: "traded", entityId: BOAT, creatureId: CREATURE, trade, done: stage === 3 };
      store.applyEvent({ seq: seq++, worldId: store.worldId ?? "wld_island", tick: store.tick, simMillis: store.simMillis, wallUnixMillis: 0,
        ...(payload.type === "traded" ? { actorId: CREATURE } : {}), subjectIds: [BOAT], payload });
    }
    last = stage;
    // Two goods on the shore show how a kite and a lantern behave when placed.
    for (const [item, z] of [["kite", 38.25], ["paper_lantern", 40.25]] as const) {
      const at = { x: -105.25, y: place.floor(-105.25, z), z };
      const prop: Entity = { id: item === "kite" ? "ent_pretendkite" : "ent_pretendlantern", kind: "prop", assetId: `furniture.${item}`, placedItemType: `furniture.${item}`,
        transform: { position: at, yaw: 0 }, construction: { anchor: place.anchor(at), footprint: { width: 1, depth: 1 }, rotation: 0, state: "complete", progress: 1 } };
      store.entities.set(prop.id, prop);
    }
    return t;
  };
}
