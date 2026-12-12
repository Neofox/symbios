package capabilities_test

import (
	"errors"
	"os"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/capabilities"
)

func TestCheckPolicy(t *testing.T) {
	raw, err := os.ReadFile("../../contracts/v1/fixtures/valid/CapabilityDefinition/observe-weather.json")
	if err != nil {
		t.Fatal(err)
	}
	base, err := contracts.Decode[contracts.CapabilityDefinition](raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := capabilities.CheckPolicy(base); err != nil {
		t.Fatalf("fixture should pass: %v", err)
	}
	cases := []struct {
		effect   contracts.EffectClass
		approval contracts.ApprovalPolicy
		ok       bool
	}{
		{"", contracts.ApprovalPolicyNone, false},
		{"unknown", contracts.ApprovalPolicyHumanEachUse, false},
		{contracts.EffectClassObserve, "unknown", false},
		{contracts.EffectClassWorkshopCompute, "", false},
		{contracts.EffectClassWorkshopCompute, "unknown", false},
		{contracts.EffectClassPhysicalActuation, contracts.ApprovalPolicyHumanEachUse, false},
		{contracts.EffectClassExternalNetwork, contracts.ApprovalPolicyHumanOnInstall, false},
		{contracts.EffectClassExternalNetwork, contracts.ApprovalPolicyHumanEachUse, true},
		{contracts.EffectClassPublish, contracts.ApprovalPolicyNone, false},
		{contracts.EffectClassWorkshopCompute, contracts.ApprovalPolicyNone, false},
		{contracts.EffectClassWorkshopCompute, contracts.ApprovalPolicyHumanOnInstall, true},
		{contracts.EffectClassVirtualWorld, contracts.ApprovalPolicyNone, true},
	}
	for _, c := range cases {
		d := base
		d.EffectClass, d.Approval = c.effect, c.approval
		err := capabilities.CheckPolicy(d)
		if (err == nil) != c.ok || (err != nil && !errors.Is(err, capabilities.ErrPolicy)) {
			t.Errorf("%s/%s: got %v, want ok=%v", c.effect, c.approval, err, c.ok)
		}
	}
}
