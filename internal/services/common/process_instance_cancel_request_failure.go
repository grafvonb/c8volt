// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package common

import (
	"net/http"

	"github.com/grafvonb/c8volt/internal/services/httpc"
)

// PurgeRootCancellationRequestFailure identifies an approved root's POST
// response as a reconciliation candidate, not as accepted cancellation.
type PurgeRootCancellationRequestFailure struct {
	RootKey    string
	StatusCode int
	cause      error
}

// MarkPurgeRootCancellationRequestFailure wraps only typed 404/409 errors.
// Call it at the approved root's cancellation POST response boundary.
func MarkPurgeRootCancellationRequestFailure(key string, err error) error {
	_, _, status, _ := httpc.FailureDetails(err)
	if status != http.StatusNotFound && status != http.StatusConflict {
		return err
	}
	return &PurgeRootCancellationRequestFailure{RootKey: key, StatusCode: status, cause: err}
}

// Error preserves the original failure text for existing error consumers.
func (e *PurgeRootCancellationRequestFailure) Error() string { return e.cause.Error() }

// Unwrap preserves the original HTTP annotation and domain error class.
func (e *PurgeRootCancellationRequestFailure) Unwrap() error { return e.cause }
