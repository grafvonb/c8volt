// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ferrors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/exitcode"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	"github.com/grafvonb/c8volt/toolx"
)

// mutationError preserves inspection of mutation, connection and local admission facts without
// changing the class chain used by ordinary normalization and exit handling.
type mutationError struct{ classified, cause error }

// Error returns the classified text used by existing machine error results.
func (e *mutationError) Error() string { return e.classified.Error() }

// Unwrap exposes the selected class chain, keeping ordinary classification priority intact.
func (e *mutationError) Unwrap() error { return e.classified }

// Cause exposes the original error tree for collecting failure annotations.
func (e *mutationError) Cause() error { return e.cause }

// As delegates typed cause inspection to the original annotated error.
func (e *mutationError) As(target any) bool { return errors.As(e.cause, target) }

// Is preserves the selected facade class while allowing non-class causes to be inspected.
// Inner facade classes are deliberately hidden so they cannot change exit classification.
func (e *mutationError) Is(target error) bool {
	// Inner facade classes must not override the selected outer class.
	switch target {
	case ErrInvalidInput, ErrLocalPrecondition, ErrUnsupported, ErrNotFound, ErrConflict, ErrTimeout, ErrUnavailable, ErrMalformedResponse, ErrInternal:
		return errors.Is(e.classified, target)
	}
	return errors.Is(e.cause, target)
}

// Class is the bounded machine-facing classification for CLI failures.
type Class string

const (
	ClassInvalidInput      Class = "invalid_input"
	ClassLocalPrecondition Class = "local_precondition"
	ClassUnsupported       Class = "unsupported"
	ClassNotFound          Class = "not_found"
	ClassConflict          Class = "conflict"
	ClassTimeout           Class = "timeout"
	ClassUnavailable       Class = "unavailable"
	ClassMalformedResponse Class = "malformed_response"
	ClassInternal          Class = "internal"
)

var (
	ErrInvalidInput      = errors.New("invalid input")
	ErrLocalPrecondition = errors.New("local precondition failed")
	ErrUnsupported       = errors.New("unsupported capability")
	ErrNotFound          = errors.New("resource not found")
	ErrConflict          = errors.New("conflict")
	ErrTimeout           = errors.New("operation timed out")
	ErrUnavailable       = errors.New("service unavailable")
	ErrMalformedResponse = errors.New("malformed response")
	ErrInternal          = errors.New("internal error")
	ErrFailedFast        = errors.New("operation failed fast due to context cancellation")

	// Legacy aliases kept for existing call sites and downstream `errors.Is` checks.
	ErrBadRequest   = ErrInvalidInput
	ErrInvalidState = ErrInvalidInput
)

// NormalizeDomain maps service/domain transport and payload errors into the shared CLI model.
func NormalizeDomain(err error) error {
	if err == nil {
		return nil
	}

	cause := purgePrimaryCause(err)
	switch {
	case isNormalized(err):
		return err
	case errors.Is(cause, domain.ErrBadRequest),
		errors.Is(cause, domain.ErrValidation):
		return wrap(ErrInvalidInput, err)
	case errors.Is(cause, domain.ErrUnauthorized),
		errors.Is(cause, domain.ErrForbidden),
		errors.Is(cause, domain.ErrPrecondition):
		return wrap(ErrLocalPrecondition, err)
	case errors.Is(cause, domain.ErrUnsupported):
		return wrap(ErrUnsupported, err)
	case errors.Is(cause, domain.ErrNotFound):
		return wrap(ErrNotFound, err)
	case errors.Is(cause, domain.ErrConflict):
		return wrap(ErrConflict, err)
	case errors.Is(cause, domain.ErrGatewayTimeout),
		errors.Is(cause, context.DeadlineExceeded):
		return wrap(ErrTimeout, err)
	case errors.Is(cause, domain.ErrRateLimited),
		errors.Is(cause, domain.ErrUnavailable):
		return wrap(ErrUnavailable, err)
	case errors.Is(cause, domain.ErrMalformedResponse):
		return wrap(ErrMalformedResponse, err)
	case errors.Is(cause, domain.ErrUpstream),
		errors.Is(cause, domain.ErrInternal):
		return wrap(ErrInternal, err)
	default:
		return err
	}
}

// NormalizeLocal maps local configuration, lifecycle, and unsupported-version errors into the shared CLI model.
func NormalizeLocal(err error) error {
	if err == nil {
		return nil
	}

	cause := purgePrimaryCause(err)
	switch {
	case isNormalized(err):
		return err
	case errors.Is(cause, services.ErrNoConfig),
		errors.Is(cause, services.ErrNoHTTPClient),
		errors.Is(cause, services.ErrNoLogger):
		return wrap(ErrLocalPrecondition, err)
	case errors.Is(cause, services.ErrUnknownAPIVersion):
		return wrap(ErrUnsupported, err)
	case errors.Is(cause, toolx.ErrUnknownCamundaVersion):
		return wrap(ErrUnsupported, err)
	case errors.Is(cause, context.Canceled),
		errors.Is(cause, ErrFailedFast):
		return wrap(ErrLocalPrecondition, err)
	default:
		return err
	}
}

// purgePrimaryCause keeps related evidence from changing the failure class.
func purgePrimaryCause(err error) error {
	for failure, ok := err.(*domain.PurgeRootCancellationFailure); ok; failure, ok = err.(*domain.PurgeRootCancellationFailure) {
		err = failure.Primary
	}
	return err
}

// PurgeDiagnosticCause returns the cause that stopped the purge. Related
// request and observation errors remain available on the original error.
func PurgeDiagnosticCause(err error) error {
	var failure *domain.PurgeRootCancellationFailure
	if errors.As(err, &failure) {
		return purgePrimaryCause(failure)
	}
	return err
}

// Normalize is the shared CLI normalization entry point used before rendering or
// exit-code resolution. It classifies failures but intentionally preserves the
// wrapped detail text; upstream wrappers own message deduplication.
func Normalize(err error) error {
	if err == nil {
		return nil
	}

	err = NormalizeLocal(err)
	err = NormalizeDomain(err)

	if isNormalized(err) {
		return err
	}

	return wrap(ErrInternal, err)
}

// WrapClass applies a shared CLI failure class without changing the wrapped
// error text. It must not become a second message-composition layer.
func WrapClass(classErr error, err error) error {
	return wrap(classErr, err)
}

// FromDomain normalizes domain/service errors without applying local CLI error classification.
func FromDomain(err error) error {
	return NormalizeDomain(err)
}

// Classify returns the machine-facing failure class after full normalization.
func Classify(err error) Class {
	switch normalized := Normalize(err); {
	case normalized == nil:
		return ""
	case errors.Is(normalized, ErrInvalidInput):
		return ClassInvalidInput
	case errors.Is(normalized, ErrLocalPrecondition):
		return ClassLocalPrecondition
	case errors.Is(normalized, ErrUnsupported):
		return ClassUnsupported
	case errors.Is(normalized, ErrNotFound):
		return ClassNotFound
	case errors.Is(normalized, ErrConflict):
		return ClassConflict
	case errors.Is(normalized, ErrTimeout):
		return ClassTimeout
	case errors.Is(normalized, ErrUnavailable):
		return ClassUnavailable
	case errors.Is(normalized, ErrMalformedResponse):
		return ClassMalformedResponse
	default:
		return ClassInternal
	}
}

// ExitCode maps a normalized or raw error to the process exit code used by CLI entry points.
func ExitCode(err error) int {
	switch Classify(err) {
	case "":
		return exitcode.OK
	case ClassInvalidInput:
		return exitcode.InvalidArgs
	case ClassNotFound:
		return exitcode.NotFound
	case ClassTimeout:
		return exitcode.Timeout
	case ClassUnavailable:
		return exitcode.Unavailable
	case ClassConflict:
		return exitcode.Conflict
	default:
		return exitcode.Error
	}
}

// ResolveExitCode applies the --no-err-codes behavior after deriving the standard exit code.
// noErrCodes forces success for failures so shell callers can opt out of non-zero exits while still receiving error output.
func ResolveExitCode(noErrCodes bool, err error) int {
	code := ExitCode(err)
	if err != nil && noErrCodes {
		return exitcode.OK
	}
	return code
}

// Outcome returns the compact result label used in machine-readable error envelopes.
func Outcome(err error) string {
	switch Classify(err) {
	case "":
		return ""
	case ClassInvalidInput:
		return "invalid"
	default:
		return "failed"
	}
}

// HandleAndExitOK logs a success message and terminates the process with the OK exit code.
func HandleAndExitOK(log *slog.Logger, message string) {
	log.Info(message)
	os.Exit(exitcode.OK)
}

// HandleAndExit normalizes, logs, and exits for CLI entry points.
// noErrCodes mirrors --no-err-codes and can turn a failure into an OK process status.
func HandleAndExit(log *slog.Logger, noErrCodes bool, err error) {
	if err == nil {
		os.Exit(exitcode.OK)
	}

	err = Normalize(err)
	log.Error(err.Error())
	os.Exit(ResolveExitCode(noErrCodes, err))
}

// isNormalized reports whether err already carries one of the shared facade error sentinels.
func isNormalized(err error) bool {
	return errors.Is(err, ErrInvalidInput) ||
		errors.Is(err, ErrLocalPrecondition) ||
		errors.Is(err, ErrUnsupported) ||
		errors.Is(err, ErrNotFound) ||
		errors.Is(err, ErrConflict) ||
		errors.Is(err, ErrTimeout) ||
		errors.Is(err, ErrUnavailable) ||
		errors.Is(err, ErrMalformedResponse) ||
		errors.Is(err, ErrInternal)
}

// wrap attaches a failure-class sentinel while preserving error text exactly once.
// Mutation, connection and local admission annotations retain original causes; ordinary
// errors keep the established class-only wrapping contract.
func wrap(classErr error, err error) error {
	if err == nil || errors.Is(err, classErr) {
		return err
	}
	classified := fmt.Errorf("%w: %v", classErr, err)
	var failure *domain.ProcessInstanceMutationFailure
	var purgeFailure *domain.PurgeRootCancellationFailure
	if errors.As(err, &failure) || errors.As(err, &purgeFailure) || httpc.IsRequestRateWaitError(err) || httpc.HasFailureDetails(err) {
		return &mutationError{classified: classified, cause: err}
	}
	return classified
}
