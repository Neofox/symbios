package models

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"

	"symbios/generated/go/contracts"
	"symbios/internal/mind/budget"
)

// FromEnv sets up the models by the operator's settings. Without a key, a
// lasting ledger or prices that a person has confirmed there are none, and why
// says what is missing. That is no error: the creature lives on without them.
func FromEnv(env func(string) string, store budget.Store, creature contracts.EntityID, log *slog.Logger) (t *Thinker, why string, err error) {
	policy := budget.DefaultPolicy()
	if v := env("SYMBIOS_MONTH_USD"); v != "" {
		dollars, err := strconv.ParseFloat(v, 64)
		if err != nil || !(dollars > 0 && dollars*1e6 <= float64(policy.MonthlyAllowance)) {
			return nil, "", fmt.Errorf("SYMBIOS_MONTH_USD is the most a month may cost in dollars, at most %d", policy.MonthlyAllowance/1_000_000)
		}
		// It stops a tenth before that, as by default: the provider may count
		// something that the ledger does not see.
		policy.MonthlyAllowance = int64(math.Floor(dollars * 1e6))
		policy.StopThreshold = policy.MonthlyAllowance / 10 * 9
	}
	if name, limit := env("SYMBIOS_TRIAL"), env("SYMBIOS_TRIAL_USD"); name != "" || limit != "" {
		dollars, err := strconv.ParseFloat(limit, 64)
		if err != nil || name == "" || !(dollars > 0) || dollars*1e6 > float64(policy.StopThreshold) {
			return nil, "", fmt.Errorf("SYMBIOS_TRIAL and SYMBIOS_TRIAL_USD name a trial and its limit in dollars, at most %.2f", float64(policy.StopThreshold)/1e6)
		}
		policy.Trial = budget.Trial{Name: name, Limit: int64(math.Floor(dollars * 1e6))}
	}
	quick, small, deep := Defaults()
	for name, to := range map[string]*string{"SYMBIOS_QUICK_MODEL": &quick.ID, "SYMBIOS_SMALL_MODEL": &small.ID, "SYMBIOS_SMALL_EFFORT": &small.Effort,
		"SYMBIOS_DEEP_MODEL": &deep.ID, "SYMBIOS_DEEP_EFFORT": &deep.Effort} {
		if v := env(name); v != "" {
			*to = v
		}
	}
	file, key := env("SYMBIOS_PRICING_FILE"), env("OPENAI_API_KEY")
	switch {
	case store == nil:
		return nil, "no database of its own (SYMBIOS_MIND_DATABASE_URL), so nothing would remember what was spent", nil
	case file == "":
		return nil, "no prices (SYMBIOS_PRICING_FILE)", nil
	case key == "":
		return nil, "no key (OPENAI_API_KEY)", nil
	}
	prices, err := budget.LoadPriceTable(file)
	if err != nil {
		return nil, "", err
	}
	ledger, err := budget.NewLedger(store, prices, policy, nil)
	if err != nil {
		return nil, "", err
	}
	if err := ledger.Ready(); err != nil {
		if errors.Is(err, budget.ErrPricingUnverified) {
			return nil, "nobody has confirmed the prices in " + file, nil
		}
		return nil, "", err
	}
	for _, m := range []Model{quick, small, deep} {
		if _, ok := prices.Lookup(m.ID); !ok {
			return nil, "", fmt.Errorf("%s has no price for %s", file, m.ID)
		}
	}
	api := NewOpenAI(key)
	return &Thinker{Ledger: ledger, Judger: api, Writer: api, Quick: quick, Small: small, Deep: deep, Creature: creature, Log: log}, "", nil
}
