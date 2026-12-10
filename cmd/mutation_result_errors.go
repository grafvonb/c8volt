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
		log.Error(operation + ": could not write result")
		if operationErr != nil {
			exitAfterRenderedResult(noErrCodes, operationErr)
		}
		exitAfterRenderedResult(noErrCodes, renderErr)
	}
	if operationErr != nil {
		if !commandUsesSharedEnvelope(cmd, pickMode()) {
			log.Error(humanFailure)
		}
		exitAfterRenderedResult(noErrCodes, operationErr)
	}
}
