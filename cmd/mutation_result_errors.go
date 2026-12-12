// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"log/slog"

	"github.com/spf13/cobra"
)

// finishMutationResult owns the post-render error boundary for incident and variable
// mutations. A failed write never triggers another envelope or replaces an existing
// operation classification; a rendered JSON failure needs no human error record.
func finishMutationResult(cmd *cobra.Command, log *slog.Logger, noErrCodes bool, operationErr, renderErr error, operation, humanFailure string) {
	if renderErr != nil {
		exitAfterRenderedResult(noErrCodes, mutationResultWriteError(log, operationErr, renderErr, operation))
	}
	if operationErr != nil {
		if !commandUsesSharedEnvelope(cmd, pickMode()) {
			log.Error(humanFailure)
		}
		exitAfterRenderedResult(noErrCodes, operationErr)
	}
}

// mutationResultWriteError reports a failed write once and retains the original
// operation error when both the operation and its result write fail.
func mutationResultWriteError(log *slog.Logger, operationErr, renderErr error, operation string) error {
	log.Error(operation + ": could not write result")
	if operationErr != nil {
		return operationErr
	}
	return renderErr
}
