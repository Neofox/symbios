import type {
  ActionParams,
  DecisionDraft,
  DraftAction,
  DraftGoalChange,
  GoalChange,
  JournalDraft,
  MemoryWrite,
} from "@symbios/contracts";

export interface ProposalParts {
  actions: ActionParams[];
  goalChanges: GoalChange[];
  memoryWrites: MemoryWrite[];
  journalEntry?: JournalDraft;
  proposedName?: string;
}

export class DraftError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "DraftError";
  }
}

function need<T>(v: T | null, field: string, kind: string): T {
  if (v === null) throw new DraftError(`${kind}: ${field} is required`);
  return v;
}

function one<A, B>(a: A | null, b: B | null, fields: string, kind: string): void {
  if ((a === null) === (b === null)) throw new DraftError(`${kind}: exactly one of ${fields} is required`);
}

/** Maps the flat strict-output action to the typed ActionParams variant. */
export function toAction(d: DraftAction): ActionParams {
  const k = d.kind;
  switch (k) {
    case "move_to":
      one(d.targetEntityId, d.position, "targetEntityId/position", k);
      return d.targetEntityId !== null ? { kind: k, targetEntityId: d.targetEntityId } : { kind: k, position: d.position! };
    case "inspect":
    case "drink":
    case "water":
    case "pick_up":
      return { kind: k, targetEntityId: need(d.targetEntityId, "targetEntityId", k) };
    case "gather":
      one(d.targetEntityId, d.sceneryId, "targetEntityId/sceneryId", k);
      return {
        kind: k,
        ...(d.targetEntityId !== null ? { targetEntityId: d.targetEntityId } : { sceneryId: d.sceneryId! }),
        ...(d.itemType !== null ? { itemType: d.itemType } : {}),
        ...(d.maxQuantity !== null ? { maxQuantity: d.maxQuantity } : {}),
      };
    case "eat":
      one(d.itemType, d.targetEntityId, "itemType/targetEntityId", k);
      return d.itemType !== null ? { kind: k, itemType: d.itemType } : { kind: k, targetEntityId: d.targetEntityId! };
    case "rest":
    case "wait":
      return { kind: k, durationMillis: need(d.durationMillis, "durationMillis", k) };
    case "sleep":
      return {
        kind: k,
        ...(d.targetEntityId !== null ? { targetEntityId: d.targetEntityId } : {}),
        ...(d.durationMillis !== null ? { maxDurationMillis: d.durationMillis } : {}),
      };
    case "plant":
      return { kind: k, itemType: need(d.itemType, "itemType", k), cell: { ...need(d.cell, "cell", k) } };
    case "craft":
      return {
        kind: k,
        recipeId: need(d.recipeId, "recipeId", k),
        ...(d.targetEntityId !== null ? { stationEntityId: d.targetEntityId } : {}),
      };
    case "place":
      return {
        kind: k,
        itemType: need(d.itemType, "itemType", k),
        cell: { ...need(d.cell, "cell", k) },
        rotation: need(d.rotation, "rotation", k),
      };
    case "dig":
      return { kind: k, cell: { ...need(d.cell, "cell", k) } };
    case "build_block":
      return { kind: k, itemType: need(d.itemType, "itemType", k), cell: { ...need(d.cell, "cell", k) } };
    case "clear":
      return { kind: k, sceneryId: need(d.sceneryId, "sceneryId", k) };
  }
}

export function toGoalChange(d: DraftGoalChange): GoalChange {
  switch (d.op) {
    case "create":
      return {
        op: "create",
        title: need(d.title, "title", d.op),
        motivation: need(d.motivation, "motivation", d.op),
        priority: need(d.priority, "priority", d.op),
        completionCriteria: need(d.completionCriteria, "completionCriteria", d.op),
        ...(d.parentGoalId !== null ? { parentGoalId: d.parentGoalId } : {}),
      };
    case "set_status":
      return { op: "set_status", goalId: need(d.goalId, "goalId", d.op), status: need(d.status, "status", d.op) };
    case "set_priority":
      return { op: "set_priority", goalId: need(d.goalId, "goalId", d.op), priority: need(d.priority, "priority", d.op) };
  }
}

/**
 * Converts a schema-valid DecisionDraft into proposal parts. Range and
 * pattern checks happen afterwards when the whole DecisionProposal is
 * validated against its contract.
 */
export function fromDraft(draft: DecisionDraft): ProposalParts {
  const parts: ProposalParts = {
    actions: draft.actions.map(toAction),
    goalChanges: draft.goalChanges.map(toGoalChange),
    memoryWrites: draft.memoryWrites.map((m) => ({ ...m })),
  };
  const j = draft.journalEntry;
  if (j !== null) {
    parts.journalEntry = {
      body: j.body,
      referencedEventSeqs: j.referencedEventSeqs,
      referencedMemoryIds: j.referencedMemoryIds,
      ...(j.title !== null ? { title: j.title } : {}),
      ...(j.mood !== null ? { mood: j.mood } : {}),
    };
  }
  if (draft.proposedName !== null) parts.proposedName = draft.proposedName;
  return parts;
}
