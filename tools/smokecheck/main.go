// Command smokecheck calls the live mind through the runtime's Go MindClient
// (request and result validated against the contracts on the Go side).
// Used by scripts/smoke.sh; not part of the runtime binary.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smokecheck:", err)
		os.Exit(1)
	}
}

func run() error {
	raw, err := os.ReadFile("contracts/v1/fixtures/valid/DecisionRequest/rule-based-no-budget.json")
	if err != nil {
		return err
	}
	req, err := contracts.Decode[contracts.DecisionRequest](raw)
	if err != nil {
		return err
	}
	req.DeadlineUnixMillis = contracts.UnixMillis(time.Now().Add(10 * time.Second).UnixMilli())
	c := &runtime.MindClient{BaseURL: os.Getenv("SMOKE_MIND_URL"), Token: os.Getenv("SMOKE_MIND_TOKEN")}
	res, err := c.Decide(context.Background(), req)
	if err != nil {
		return err
	}
	if res.DecisionProposal == nil || len(res.DecisionProposal.Actions) == 0 {
		return fmt.Errorf("expected a proposal with actions, got %+v", res)
	}
	fmt.Printf("  ok  Go MindClient round-trip validates (%d actions, provider %s)\n", len(res.DecisionProposal.Actions), res.DecisionProposal.Provider)
	return nil
}
