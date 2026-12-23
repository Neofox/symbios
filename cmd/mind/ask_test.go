package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"symbios/internal/mind"
	"symbios/internal/mind/budget"
	"symbios/internal/mind/budget/budgettest"
	"symbios/internal/mind/models"
)

// echo is a made-up provider. It fails from its third request on.
type echo struct{ calls int }

func (e *echo) Judge(_ context.Context, q models.JudgeRequest) (models.JudgeResult, error) {
	e.calls++
	return models.JudgeResult{Judged: map[string]mind.Judged{q.Questions[0].Name: {Permille: 870}}, Usage: &budget.Usage{Input: 2000}}, nil
}

func (e *echo) Write(context.Context, models.WriteRequest) (models.WriteResult, error) {
	if e.calls++; e.calls > 2 {
		return models.WriteResult{}, models.ErrBusy
	}
	return models.WriteResult{Text: `{"thought":"It is sweet.","say":"Mm!","mood":null,"keepGoing":true,"steps":[],"project":[],"work":[],"tune":[],"letter":null,"remember":null,"keepInMind":[],"name":null,"ponder":null,"guesses":[{"says":"food","kind":"material.plum","items":[]}]}`, Usage: &budget.Usage{Input: 3000, Output: 500, Reasoning: 300}}, nil
}

func TestAskSaysWhatEachThoughtCost(t *testing.T) {
	l, err := budget.NewLedger(budgettest.Lasting(), budgettest.Prices(), budget.Trial{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	made := &echo{}
	quick, small, deep := models.Defaults()
	quick.ID, small.ID, deep.ID = "made-up-quick", "made-up-small", "made-up-deep"
	th := &models.Thinker{Ledger: l, Judger: made, Writer: made, Quick: quick, Small: small, Deep: deep, Creature: "ent_000001", Log: slog.New(slog.DiscardHandler)}
	file := filepath.Join(t.TempDir(), "questions.json")
	facts, scene := `{"hour":"morning","holds":[],"sees":[],"asksAbout":[],"goodToEat":[],"notFood":[]}`, `{"now":"day 1, 08:00, morning","inYourPack":["1 material.plum"]}`
	if err := os.WriteFile(file, []byte(`[{"id":"req_1","layer":2,"about":"strange","of":["material.plum"],"facts":`+facts+`,"judge":[{"name":"food material.plum","ask":"Is it?"}]},
		{"id":"req_2","layer":3,"about":"musing","scene":`+scene+`},{"id":"req_3","layer":4,"about":"pondering","scene":`+scene+`},{"id":"req_4","layer":4,"about":"pondering","scene":`+scene+`}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := ask(t.Context(), th, file, &out); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("it went on after a question without an answer: %v", err)
	}
	// 2,000 tokens in; then 3,000 in and 500 out; and nothing for the one that was turned away.
	for _, want := range []string{"0.00200", "food material.plum", "0.87", "0.00800", "It is sweet.", "says: Mm!", "- food material.plum", "in all 0.01000 dollars"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
	if made.calls != 3 {
		t.Errorf("%d requests", made.calls)
	}
}
