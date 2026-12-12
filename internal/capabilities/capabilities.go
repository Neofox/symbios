// Package capabilities is the registry of versioned, typed, approved
// capabilities a creature may invoke beyond the built-in action set. A
// capability is never code written by a model and executed on the host: it is
// a reviewed adapter with input/output contracts, a quota, an approval policy
// and an effect class.
//
// Ownership: Wave 3 (registry, approval workflow). Wave 0A fixes the
// CapabilityDefinition contract and the policy invariants below so later
// waves cannot loosen them by accident.
package capabilities

import (
	"context"
	"errors"
	"fmt"

	"symbios/generated/go/contracts"
)

// Registry resolves approved capabilities.
type Registry interface {
	Get(ctx context.Context, id contracts.CapabilityID, version int64) (contracts.CapabilityDefinition, error)
	List(ctx context.Context) ([]contracts.CapabilityDefinition, error)
}

// ErrPolicy reports a definition that violates the baseline policy.
var ErrPolicy = errors.New("capabilities: policy violation")

// CheckPolicy enforces the invariants every registry must apply on install:
//   - physical_actuation is out of scope until a dedicated safety review;
//   - external_network and publish require human approval on every use;
//   - workshop_compute requires approval at install at least.
func CheckPolicy(d contracts.CapabilityDefinition) error {
	if !d.Approval.Valid() {
		return fmt.Errorf("%w: %s: unknown approval policy", ErrPolicy, d.CapabilityID)
	}
	switch d.EffectClass {
	case contracts.EffectClassObserve, contracts.EffectClassVirtualWorld:
		// No additional approval requirement.
	case contracts.EffectClassPhysicalActuation:
		return fmt.Errorf("%w: %s: physical actuation is not permitted", ErrPolicy, d.CapabilityID)
	case contracts.EffectClassExternalNetwork, contracts.EffectClassPublish:
		if d.Approval != contracts.ApprovalPolicyHumanEachUse {
			return fmt.Errorf("%w: %s: %s requires human_each_use approval", ErrPolicy, d.CapabilityID, d.EffectClass)
		}
	case contracts.EffectClassWorkshopCompute:
		if d.Approval == contracts.ApprovalPolicyNone {
			return fmt.Errorf("%w: %s: workshop_compute requires human approval", ErrPolicy, d.CapabilityID)
		}
	default:
		return fmt.Errorf("%w: %s: unknown effect class", ErrPolicy, d.CapabilityID)
	}
	return nil
}
