// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	flagResolveIncidentKeys []string
)

// resolveIncidentCmd resolves explicit incident keys and retains partial failure evidence.
var resolveIncidentCmd = &cobra.Command{
	Use:   "incident",
	Short: "Resolve incidents by key",
	Long: `Resolve incidents by key.

Provide repeated --key values or newline-separated keys from stdin with '-'. Each unique incident is resolved once. By default c8volt waits until it is no longer active.

Failures retain partial results and the original exit status, including with --no-wait.
JSON returns one failed result. Other formats report a compact error with outcome counts;
use --verbose for per-incident facts and --debug for redacted HTTP diagnostics.`,
	Example: `  c8volt resolve incident --key <incident-key>
  c8volt resolve incident --key <incident-key> --key <another-incident-key>`,
	Aliases: []string{"inc"},
	Args: func(cmd *cobra.Command, args []string) error {
		return validateOptionalDashArg(args)
	},
	Run: func(cmd *cobra.Command, args []string) {
		cli, log, cfg, err := NewCli(cmd)
		if err != nil {
			handleNewCliError(cmd, log, cfg, fmt.Errorf("initializing client: %w", err))
		}
		if err := requireAutomationSupport(cmd); err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, err)
		}
		if cmd.Flags().Changed("workers") && flagWorkers < 1 {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, invalidFlagValuef("--workers must be positive integer"))
		}
		if err := validateResolveJSONGuardrails("incident"); err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, err)
		}
		stdinKeys, err := readKeysIfDash(args)
		if err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, err)
		}
		keys := mergeAndValidateKeys(cmd, flagResolveIncidentKeys, stdinKeys, log, cfg).Unique()
		if len(keys) == 0 {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, localPreconditionError(fmt.Errorf("no incident keys provided or found to resolve")))
		}
		if ok, firstBadKey, _ := validateKeys(keys); !ok {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, invalidFlagValuef("incident key %q is not a valid key", firstBadKey))
		}

		results, err := cli.ResolveIncidents(cmd.Context(), keys, flagWorkers, collectOptions()...)
		renderErr := renderIncidentResolutionResults(cmd, results, err)
		finishMutationResult(cmd, log, cfg.App.NoErrCodes, err, renderErr, "resolve incidents", formatIncidentResolutionFailure(results, err))
	},
}

func init() {
	resolveCmd.AddCommand(resolveIncidentCmd)

	fs := resolveIncidentCmd.Flags()
	fs.StringSliceVarP(&flagResolveIncidentKeys, "key", "k", nil, "incident key(s) to resolve; repeat or combine with stdin '-'")
	fs.BoolVar(&flagDryRun, "dry-run", false, "preview incident resolutions without submitting mutation")
	fs.BoolVar(&flagNoWait, "no-wait", false, "return after the resolution request is accepted without incident confirmation")
	fs.IntVarP(&flagWorkers, "workers", "w", 0, "maximum concurrent workers; omit for an automatic limit")
	fs.BoolVar(&flagNoWorkerLimit, "no-worker-limit", false, "use all queued jobs as workers when --workers is unset")
	fs.BoolVar(&flagFailFast, "fail-fast", false, "stop scheduling new incident resolutions after the first error")

	useInvalidInputFlagErrors(resolveIncidentCmd)
	setCommandMutation(resolveIncidentCmd, CommandMutationStateChanging)
	setContractSupport(resolveIncidentCmd, ContractSupportFull)
	setAutomationSupport(resolveIncidentCmd, AutomationSupportFull, "supports shared machine output and per-incident mutation results")
}
