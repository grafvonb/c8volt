// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package common

import (
	"fmt"

	d "github.com/grafvonb/c8volt/internal/domain"
)

// ValidatePurgeProcessInstanceObservation checks immutable approved identity and
// a recognized live or terminal state. Confirmed absence comes only from a failed lookup.
func ValidatePurgeProcessInstanceObservation(approved, observed d.ProcessInstance) error {
	if observed.Key != approved.Key || observed.ParentKey != approved.ParentKey ||
		observed.ProcessDefinitionKey != approved.ProcessDefinitionKey || observed.TenantId != approved.TenantId {
		return fmt.Errorf("%w: process-instance identity differs from approved purge scope", d.ErrMalformedResponse)
	}
	if !observed.State.In(d.StateActive, d.StateSuspended, d.StateCompleted, d.StateCanceled, d.StateTerminated) {
		return fmt.Errorf("%w: unrecognized approved process-instance state", d.ErrMalformedResponse)
	}
	return nil
}
