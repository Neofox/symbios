package models

import (
	"encoding/json/v2"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"symbios/internal/mind/budget"
	"symbios/internal/mind/budget/budgettest"
)

func TestSettings(t *testing.T) {
	prices := budgettest.Prices()
	for i, id := range []string{"gpt-6-luna", "gpt-6.1-terra", "gpt-6.2-sol"} {
		prices.Models[i].Model = id
	}
	write := func(p budget.PriceTable) string {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "pricing.json")
		if err := os.WriteFile(file, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	good := write(prices)
	unconfirmed := prices
	unconfirmed.Verified = false
	short := prices
	short.Models = prices.Models[:2]
	for name, c := range map[string]struct {
		env   map[string]string
		store budget.Store
		why   string // part of what is missing
		err   bool
	}{
		"all there":         {env: map[string]string{"OPENAI_API_KEY": "x", "SYMBIOS_PRICING_FILE": good}, store: budgettest.Lasting()},
		"a trial":           {env: map[string]string{"OPENAI_API_KEY": "x", "SYMBIOS_PRICING_FILE": good, "SYMBIOS_TRIAL": "first-day", "SYMBIOS_TRIAL_USD": "3"}, store: budgettest.Lasting()},
		"nothing at all":    {why: "database"},
		"no key":            {env: map[string]string{"SYMBIOS_PRICING_FILE": good}, store: budgettest.Lasting(), why: "key"},
		"no prices":         {env: map[string]string{"OPENAI_API_KEY": "x"}, store: budgettest.Lasting(), why: "prices"},
		"nobody confirmed":  {env: map[string]string{"OPENAI_API_KEY": "x", "SYMBIOS_PRICING_FILE": write(unconfirmed)}, store: budgettest.Lasting(), why: "confirmed"},
		"a price missing":   {env: map[string]string{"OPENAI_API_KEY": "x", "SYMBIOS_PRICING_FILE": write(short)}, store: budgettest.Lasting(), err: true},
		"in memory":         {env: map[string]string{"OPENAI_API_KEY": "x", "SYMBIOS_PRICING_FILE": good}, store: budget.NewMemoryStore(), err: true},
		"a trial unlimited": {env: map[string]string{"SYMBIOS_TRIAL": "first-day"}, err: true},
		"a limit unnamed":   {env: map[string]string{"SYMBIOS_TRIAL_USD": "3"}, err: true},
		"past the month":    {env: map[string]string{"SYMBIOS_TRIAL": "x", "SYMBIOS_TRIAL_USD": "91"}, err: true},
		"no number":         {env: map[string]string{"SYMBIOS_TRIAL": "x", "SYMBIOS_TRIAL_USD": "NaN"}, err: true},
	} {
		th, why, err := FromEnv(func(k string) string { return c.env[k] }, c.store, "ent_000001", slog.New(slog.DiscardHandler))
		if (err != nil) != c.err || (why == "") != (c.why == "") || !strings.Contains(why, c.why) || (th != nil) != (c.why == "" && !c.err) {
			t.Errorf("%s: %v, %q, %v", name, th != nil, why, err)
		}
	}
}
