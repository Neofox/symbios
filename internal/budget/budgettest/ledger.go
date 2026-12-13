package budgettest

import (
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/budget"
)

// Exercise the ledger through each real store, including replacement of the
// operator's price table across a restart with an outstanding reservation.
func checkLedger(t *testing.T, store budget.Store) {
	ctx := t.Context()
	prices := budget.PriceTable{Verified: true, Models: []budget.ModelPrice{{
		Model: "example-model", Price: budget.Price{InputPerMTok: 1_000_000, OutputPerMTok: 2_000_000},
	}}}
	now := dayA
	open := func(prices budget.PriceTable) *budget.Ledger {
		t.Helper()
		l, err := budget.NewLedger(store, prices, budget.DefaultPolicy(), func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := open(prices)
	g := budget.GrantRequest{
		RequestID: "req_ledger0001", CreatureID: "ent_000001", Mode: contracts.CognitionModeDeliberation,
		Model: "example-model", MaxAttempts: 2, MaxInputTokens: 1000, MaxOutputTokens: 100,
	}
	for _, limits := range [][2]int64{{200_001, 100}, {1000, 64_001}} {
		bad := g
		bad.MaxInputTokens, bad.MaxOutputTokens = limits[0], limits[1]
		if _, err := l.Reserve(ctx, bad); err == nil {
			t.Errorf("accepted out-of-contract token limits %v", limits)
		}
	}
	if totals, err := store.Totals(ctx, periodA, dayA); err != nil || totals != (budget.Totals{}) {
		t.Errorf("invalid grants changed totals: %+v, %v", totals, err)
	}

	grant, err := l.Reserve(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	id := grant.ReservationID
	timeout := contracts.UsageAttempt{Attempt: 1, Model: grant.Model, Status: contracts.AttemptStatusTimeout}
	valid := contracts.UsageAttempt{Attempt: 1, Model: grant.Model, Status: contracts.AttemptStatusCompleted,
		UsageReported: true, InputTokens: 10, OutputTokens: 5}
	other, cached, reasoning, input, output, negative := valid, valid, valid, valid, valid, valid
	other.Model = "another-model"
	cached.CachedInputTokens, cached.CacheWriteInputTokens = 6, 5
	reasoning.ReasoningTokens = 6
	input.InputTokens = 1001
	output.OutputTokens = 101
	negative.InputTokens = -1
	second, third := timeout, timeout
	second.Attempt, third.Attempt = 2, 3
	for _, attempts := range [][]contracts.UsageAttempt{
		{other}, {cached}, {reasoning}, {input}, {output}, {negative}, {timeout, timeout}, {timeout, second, third},
	} {
		if _, err := l.Settle(ctx, id, contracts.UsageReport{Attempts: attempts}); err == nil {
			t.Errorf("accepted inconsistent attempts %+v", attempts)
		}
	}
	r, err := store.Get(ctx, string(id))
	if err != nil || r.State != budget.StateReserved || r.Charged != int64(grant.ReservedMicrodollars) {
		t.Errorf("invalid settlement changed the reservation: %+v, %v", r, err)
	}

	g.RequestID = "req_ledger0002"
	grant, err = l.Reserve(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	openID := id
	id = grant.ReservationID
	prices.Models[0].InputPerMTok /= 2
	for _, table := range []budget.PriceTable{{}, {Verified: true}, prices} {
		if _, err := open(table).Settle(ctx, id, contracts.UsageReport{Attempts: []contracts.UsageAttempt{valid}}); err == nil {
			t.Error("settled reported usage after losing the original prices")
		}
	}
	r, err = open(prices).Settle(ctx, id, contracts.UsageReport{Attempts: []contracts.UsageAttempt{timeout}})
	if err != nil || r.State != budget.StateSettled || r.Charged != 1200 || r.Usage.UnreportedAttempts != 1 {
		t.Fatalf("unreported attempt lost its original upper bound: %+v, %v", r, err)
	}

	// Today's pacing includes the first open grant, but settled spend
	// only includes the second grant's conservative timeout charge.
	status, err := l.Status(ctx)
	if err != nil || status.TodaySettledMicrodollars != 1200 || status.ReservedMicrodollars != 2400 {
		t.Fatalf("status conflates open and settled charges: %+v, %v", status, err)
	}

	// Expiry can win the race with a valid zero-attempt fallback.
	// A late report must undo that charge, without disturbing settled calls.
	now = now.Add(5 * time.Minute)
	if n, err := l.ExpireOpen(ctx); err != nil || n != 1 {
		t.Fatalf("expire open grant: %d, %v", n, err)
	}
	empty := contracts.UsageReport{Attempts: []contracts.UsageAttempt{}}
	for range 2 {
		released, err := l.Settle(ctx, openID, empty)
		if err != nil || released.State != budget.StateReleased || released.Charged != 0 {
			t.Fatalf("late fallback: state %s, charge %d, %v", released.State, released.Charged, err)
		}
	}
	if r, err := l.Settle(ctx, id, empty); err != nil || r.State != budget.StateSettled || r.Charged != 1200 {
		t.Fatalf("late fallback changed a settled call: %+v, %v", r, err)
	}
	if status, err := l.Status(ctx); err != nil || status.SettledMicrodollars != 1200 || status.ReservedMicrodollars != 0 {
		t.Fatalf("incorrect charge after late fallback: %+v, %v", status, err)
	}
}
