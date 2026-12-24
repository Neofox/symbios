package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

const drawMillis = 2000

// The immutable portion of a gather quote is also checked on recovery.
// A particular surface may have moved or dried up since admission.
func (b *Bundle) drawParams(g *c.GatherParams) bool {
	def, _ := b.manifestDefinition(c.ActionKindGather)
	_, water := b.itemRule(waterItem)
	return water && def.Target == c.ActionTargetKindEntitySceneryOrSource &&
		g.Source != nil && g.SceneryID == nil && g.TargetEntityID == nil && g.ToolItemType == nil &&
		(g.ItemType == nil || *g.ItemType == waterItem) && (g.MaxQuantity == nil || *g.MaxQuantity == 1)
}

// checkDraw accepts any visible top cell of a body in the bounded view.
// A closer column appearing during the action does not change its target.
// The gather caller separately plans the inventory credit. A direct drink
// never needs space in the pack.
func (s *State) checkDraw(actor *c.Entity, source c.WaterSource, kind c.ActionKind) (bodySlot, c.ActionReasonCode) {
	feet, ok := s.feetOf(actor)
	if !ok || !s.seesCell(actor, cellOf(source.Cell)) {
		return 0, c.ActionReasonCodeUnknownTarget
	}
	visible, _ := s.observedWater(actor.Transform.Position, feet)
	if !slices.ContainsFunc(visible, func(w c.ObservedWater) bool { return w.BodyID == source.BodyID }) {
		return 0, c.ActionReasonCodeUnknownTarget
	}
	return s.checkVisibleDraw(actor, source, kind)
}

// The source and its body must already be in sight. Use the exact cell
// coordinates for reach, never the observation's rounded distance.
func (s *State) checkVisibleDraw(actor *c.Entity, source c.WaterSource, kind c.ActionKind) (bodySlot, c.ActionReasonCode) {
	x := s.liquids.index
	at := cellOf(source.Cell)
	y, b := x.top(at.X, at.Z)
	if b == 0 || y != at.Y || x.idOf(b) != source.BodyID || x.levelOf(b) <= x.bottom(y) || x.liquidOf(b) != s.bundle.fields.water || fixedLevel(x.kindOf(b)) {
		return 0, c.ActionReasonCodeUnknownTarget
	}
	if !s.openWater(source.BodyID, at) {
		return 0, c.ActionReasonCodeFrozen
	}
	if !s.reachesBlock(actor, kind, source.Cell) {
		return 0, c.ActionReasonCodeTargetOutOfRange
	}
	if kind == c.ActionKindDrink && !s.fields.fitsConsumption(1000) || !s.canDrawLitre(b) {
		return 0, c.ActionReasonCodeDepleted
	}
	return b, ""
}

// Do not start a soil pass here. It would rewrite the queue even on a
// refused or interrupted action. Pending credits still belong to the fields.
func (s *State) canDrawLitre(slot bodySlot) bool {
	x := s.liquids.index
	if s.runOf(x.liquidOf(slot)).ledger.DrawOut >= maxLedgerLiters {
		return false
	}
	var held fieldReservations
	for _, w := range s.fields.Withdrawals {
		owner := x.slotAt(w.Source)
		held[owner] += w.AbsorbML + w.EvaporateML
	}
	return s.reserveLiquidML(&held, slot, 1000) == 1000
}

// drawLitre commits a freshly checked debit. A direct drink exports the
// litre immediately. The gather handler commits the already planned credit.
func (s *State) drawLitre(slot bodySlot, cmd c.ActionCommand, out *StepOutput) {
	cause, operation := c.BlockChangeCauseGather, c.WaterTransferOperationDraw
	if cmd.Action.DrinkParams != nil {
		cause, operation = c.BlockChangeCauseDrink, c.WaterTransferOperationDrink
		s.fields.ConsumedML += 1000
	}
	id := s.liquids.index.idOf(slot)
	change := s.withdrawLitre(slot)
	e := s.blocksChanged(cause, nil, nil)
	e.Water = change
	emitBlocksChanged(out, cmd, e)
	emitWaterTransfer(out, cmd, c.WaterTransferredEvent{Operation: operation, BodyID: &id, AmountMl: 1000})
}

func emitWaterTransfer(out *StepOutput, cmd c.ActionCommand, transfer c.WaterTransferredEvent) {
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{cmd.CreatureID}, CorrelationID: new(c.CorrelationID(cmd.CommandID)),
		Payload: c.WorldEventPayload{WaterTransferredEvent: &transfer}})
}

func (s *State) planWaterCredit(actor *c.Entity) ([]c.ItemStack, []c.InventoryChangedEvent, c.ActionReasonCode) {
	return s.planTransfer(actor, nil, []c.ItemStack{{ItemType: waterItem, Quantity: 1}})
}
