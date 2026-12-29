// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"strings"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/grafvonb/c8volt/consts"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/spf13/cobra"
)

var (
	flagGetJobKey            string
	flagGetJobState          string
	flagGetJobType           string
	flagGetJobElementKey     string
	flagGetJobElementID      string
	flagGetJobWorker         string
	flagGetJobRetries        int32
	flagGetJobKind           string
	flagGetJobListenerEvent  string
	flagGetJobBatchSize      int32
	flagGetJobLimit          int32
	flagGetJobTotal          bool
	flagGetErrorMessageLimit int
)

var getJobCmd = &cobra.Command{
	Use:   "job",
	Short: "Inspect or search jobs",
	Long: `Inspect a job by key or search jobs within a process scope.

Job predicates and process predicates combine with AND. Use --state for job
state, --pi-state for process instance state, and --listener-event-type for
the event that triggered a listener job. --pi-key accepts one or more owning
instance keys and cannot be combined with process search predicates.
--key performs an exact job lookup and excludes search filters.
Process filters and multiple --pi-key values use literal job type, worker and
element ID matching.

Use --retries 0 to find jobs with no retries remaining. --batch-size sets the
job page size, --limit caps matching jobs, and --total counts all matches.
An empty scope returns an empty result. Incomplete discovery fails the command.

Inspection and update discover jobs independently. Manual task-listener
completion skips the listener's handler.`,
	Example: `  c8volt get job --key <job-key>
  c8volt get job --state failed --retries 0 --limit 10
  c8volt get job -b order --pi-state active --kind TASK_LISTENER --listener-event-type CANCELING
  c8volt get job --pi-key 2251799813711000,2251799813711001 --keys-only`,
	Args: func(cmd *cobra.Command, args []string) error {
		if err := cobra.NoArgs(cmd, args); err != nil {
			return silenceUsageForError(cmd, ferrors.WrapClass(ferrors.ErrInvalidInput, err))
		}
		return nil
	},
}

// runGetJob validates and renders keyed inspection or delegates scoped search to the job facade.
func runGetJob(cmd *cobra.Command, scopeFlags *jobProcessScopeFlags) {
	if err := validateGetJobFlags(cmd, scopeFlags.changed()...); err != nil {
		failBeforeCli(cmd, err)
	}
	scope, err := scopeFlags.parse(cmd)
	if err != nil {
		failBeforeCli(cmd, err)
	}
	request := newGetJobSearchRequest(cmd)
	request.ProcessScope = scope
	if scope != nil {
		if len(scope.Keys) == 1 {
			// A single instance key keeps the original query path and output behavior.
			request.ProcessInstanceKey = scope.Keys[0]
			request.ProcessScope = nil
		} else {
			request.ElementInstanceKey, err = canonicalScopedJobElementKey(request.ElementInstanceKey)
			if err != nil {
				failBeforeCli(cmd, err)
			}
		}
	}
	cli, log, cfg, err := NewCli(cmd)
	if err != nil {
		handleNewCliError(cmd, log, cfg, fmt.Errorf("error creating c8volt client: %w", err))
	}
	if err := requireAutomationSupport(cmd); err != nil {
		handleCommandError(cmd, log, cfg.App.NoErrCodes, err)
	}
	if strings.TrimSpace(flagGetJobKey) != "" {
		item, err := cli.GetJob(cmd.Context(), flagGetJobKey, collectOptions()...)
		if err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, fmt.Errorf("get job: %w", err))
		}
		if err := jobView(cmd, item); err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, fmt.Errorf("render job: %w", err))
		}
		return
	}
	if flagGetJobTotal {
		total, err := searchJobsTotal(cmd, cli, request)
		if err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, fmt.Errorf("get jobs total: %w", err), getJobSearchFailureMessage("get jobs total", request, cfg.App.CamundaVersion, err))
		}
		if err := processInstanceTotalView(cmd, total); err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, fmt.Errorf("render jobs total: %w", err))
		}
		return
	}
	result, renderedIncrementally, err := searchJobsWithPaging(cmd, cli, request)
	if err != nil {
		failure := fmt.Errorf("get jobs: %w", err)
		if commandUsesSharedEnvelope(cmd, pickMode()) && len(result.Items) > 0 {
			if renderErr := jobSearchFailureView(cmd, result, failure); renderErr != nil {
				log.Error("render jobs: could not write partial result")
			}
			exitAfterRenderedResult(cfg.App.NoErrCodes, failure)
		}
		handleCommandError(cmd, log, cfg.App.NoErrCodes, failure, getJobSearchFailureMessage("get jobs", request, cfg.App.CamundaVersion, err))
	}
	if !renderedIncrementally {
		if err := jobsView(cmd, result); err != nil {
			handleCommandError(cmd, log, cfg.App.NoErrCodes, fmt.Errorf("render jobs: %w", err))
		}
	}
}

func init() {
	getCmd.AddCommand(getJobCmd)

	fs := getJobCmd.Flags()
	fs.StringVarP(&flagGetJobKey, "key", "k", "", "job key for exact lookup; omit to list or search jobs")
	fs.StringVarP(&flagGetJobState, "state", "s", "", "Camunda job state to filter in search mode; case-insensitive")
	fs.StringVar(&flagGetJobType, "type", "", "job type to filter in search mode")
	fs.StringVar(&flagGetJobElementKey, "element-instance-key", "", "element instance key to filter in search mode")
	fs.StringVar(&flagGetJobElementID, "element-id", "", "BPMN element ID to filter in search mode")
	fs.StringVar(&flagGetJobWorker, "worker", "", "worker name to filter in search mode")
	fs.Int32Var(&flagGetJobRetries, "retries", 0, "exact retry count to filter in search mode")
	fs.StringVar(&flagGetJobKind, "kind", "", "Camunda job kind to filter in search mode; case-insensitive")
	fs.StringVar(&flagGetJobListenerEvent, "listener-event-type", "", "listener event type to filter in search mode; case-insensitive")
	fs.Int32VarP(&flagGetJobBatchSize, "batch-size", "n", consts.MaxPISearchSize, fmt.Sprintf("number of jobs to request per page; does not cap total results (max limit %d enforced by server)", consts.MaxPISearchSize))
	fs.Int32VarP(&flagGetJobLimit, "limit", "l", 0, "maximum number of matching jobs to return across all pages; omit to continue through all matches")
	fs.BoolVar(&flagGetJobTotal, "total", false, "return only the numeric total of matching jobs")
	fs.IntVar(&flagGetErrorMessageLimit, "error-message-limit", 0, "maximum characters to show for error messages; 0 keeps full messages")

	scopeFlags := registerJobProcessScopeFlags(getJobCmd)
	getJobCmd.Run = func(cmd *cobra.Command, _ []string) {
		runGetJob(cmd, scopeFlags)
	}
	useInvalidInputFlagErrors(getJobCmd)
	setCommandMutation(getJobCmd, CommandMutationReadOnly)
	setContractSupport(getJobCmd, ContractSupportFull)
	setAutomationSupport(getJobCmd, AutomationSupportFull, "supports shared machine output and unattended job reads")
}

// validateGetJobFlags checks job search controls and excludes them from exact lookups.
func validateGetJobFlags(cmd *cobra.Command, scopeFlags ...string) error {
	searchFlags := append(changedGetJobSearchFlags(cmd), scopeFlags...)
	explicitKeyWithScope := len(scopeFlags) > 0 && cmd != nil && cmd.Flags().Changed("key")
	if len(searchFlags) > 0 && (strings.TrimSpace(flagGetJobKey) != "" || explicitKeyWithScope) {
		return mutuallyExclusiveFlagsf("--key cannot be combined with job search filters: %s", strings.Join(searchFlags, ", "))
	}
	if err := validateGetJobSearchFlags(cmd); err != nil {
		return err
	}
	if flagGetErrorMessageLimit < 0 {
		return invalidFlagValuef("--error-message-limit must be non-negative")
	}
	if pickMode() == RenderModeJSON && cmd != nil && cmd.Flags().Changed("error-message-limit") {
		return mutuallyExclusiveFlagsf("--error-message-limit cannot be combined with --json")
	}
	return nil
}

// validateGetJobSearchFlags rejects invalid list/search values before the command
// creates a client or sends a Camunda search request.
func validateGetJobSearchFlags(cmd *cobra.Command) error {
	if cmd == nil {
		return nil
	}
	if flagGetJobBatchSize <= 0 || flagGetJobBatchSize > consts.MaxPISearchSize {
		return invalidFlagValuef("invalid value for --batch-size: %d, expected positive integer up to %d", flagGetJobBatchSize, consts.MaxPISearchSize)
	}
	if cmd.Flags().Changed("limit") && flagGetJobLimit <= 0 {
		return invalidFlagValuef("--limit must be positive integer")
	}
	if flagGetJobTotal {
		switch pickMode() {
		case RenderModeJSON:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --json")
		case RenderModeKeysOnly:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --keys-only")
		}
		if cmd.Flags().Changed("limit") {
			return mutuallyExclusiveFlagsf("--total cannot be combined with --limit")
		}
	}
	// Validate raw enum values before normalization can erase an invalid value.
	req := newGetJobSearchRequest(cmd)
	req.State, req.Kind, req.ListenerEventType = flagGetJobState, flagGetJobKind, flagGetJobListenerEvent
	return validateJobSearchPredicates(req)
}

// validateJobSearchPredicates shares value validation without sharing mutable command flags.
func validateJobSearchPredicates(req job.SearchRequest) error {
	if req.Retries != nil && *req.Retries < 0 {
		return invalidFlagValuef("--retries must be non-negative")
	}
	if req.ProcessInstanceKey != "" {
		if ok, firstBadKey, _ := validateKeys([]string{req.ProcessInstanceKey}); !ok {
			return invalidFlagValuef("--pi-key value %q is not a valid key", firstBadKey)
		}
	}
	if req.ElementInstanceKey != "" {
		if ok, firstBadKey, _ := validateKeys([]string{req.ElementInstanceKey}); !ok {
			return invalidFlagValuef("--element-instance-key value %q is not a valid key", firstBadKey)
		}
	}
	if req.State != "" && !validJobState(req.State) {
		return invalidFlagValuef("invalid value for --state: %q, valid values are: %s", req.State, strings.Join(validJobStates, ", "))
	}
	if req.Kind != "" && !validJobKind(req.Kind) {
		return invalidFlagValuef("invalid value for --kind: %q, valid values are: %s", req.Kind, strings.Join(validJobKinds, ", "))
	}
	if req.ListenerEventType != "" && !validJobListenerEventType(req.ListenerEventType) {
		return invalidFlagValuef("invalid value for --listener-event-type: %q, valid values are: %s", req.ListenerEventType, strings.Join(validJobListenerEventTypes, ", "))
	}
	return nil
}

// newGetJobSearchRequest maps validated command flags into the public facade
// request while preserving zero retries only when the operator supplied it.
func newGetJobSearchRequest(cmd *cobra.Command) job.SearchRequest {
	req := job.SearchRequest{
		State:              normalizedJobState(flagGetJobState),
		Type:               flagGetJobType,
		ElementInstanceKey: flagGetJobElementKey,
		ElementId:          flagGetJobElementID,
		Worker:             flagGetJobWorker,
		Kind:               normalizedJobKind(flagGetJobKind),
		ListenerEventType:  normalizedJobListenerEventType(flagGetJobListenerEvent),
		BatchSize:          flagGetJobBatchSize,
		Limit:              effectiveGetJobLimit(),
	}
	if cmd != nil && cmd.Flags().Changed("retries") {
		retries := flagGetJobRetries
		req.Retries = &retries
	}
	return req
}

func effectiveGetJobLimit() int32 {
	if flagGetJobLimit > 0 {
		return flagGetJobLimit
	}
	return 0
}

// validJobStates is the explicit job state allowlist for local search validation.
var validJobStates = []string{
	"CANCELED",
	"COMPLETED",
	"CREATED",
	"ERROR_THROWN",
	"FAILED",
	"MIGRATED",
	"RETRIES_UPDATED",
	"TIMED_OUT",
	"TIMEOUT_UPDATED",
}

// validJobKinds is the explicit Camunda v8.8-or-newer job kind allowlist for local
// search validation.
var validJobKinds = []string{
	"AD_HOC_SUB_PROCESS",
	"BPMN_ELEMENT",
	"EXECUTION_LISTENER",
	"TASK_LISTENER",
}

// validJobListenerEventTypes is the explicit Camunda v8.8-or-newer listener event
// allowlist for local search validation.
var validJobListenerEventTypes = []string{
	"ASSIGNING",
	"CANCELING",
	"COMPLETING",
	"CREATING",
	"END",
	"START",
	"UNSPECIFIED",
	"UPDATING",
}

// validJobState reports whether value is an upstream job state accepted by the
// generated Camunda job search endpoint.
func validJobState(value string) bool {
	return toolx.ValidEnumString(value, validJobStates)
}

// validJobKind reports whether value is an upstream job kind accepted by the
// generated Camunda job search endpoint.
func validJobKind(value string) bool {
	return toolx.ValidEnumString(value, validJobKinds)
}

// validJobListenerEventType reports whether value is an upstream listener event
// type accepted by the generated Camunda job search endpoint.
func validJobListenerEventType(value string) bool {
	return toolx.ValidEnumString(value, validJobListenerEventTypes)
}

func normalizedJobState(value string) string {
	return normalizedJobEnum(value, validJobStates)
}

func normalizedJobKind(value string) string {
	return normalizedJobEnum(value, validJobKinds)
}

func normalizedJobListenerEventType(value string) string {
	return normalizedJobEnum(value, validJobListenerEventTypes)
}

func normalizedJobEnum(value string, valid []string) string {
	canonical, _ := toolx.CanonicalEnumString(value, valid)
	return canonical
}

// changedGetJobSearchFlags reports existing job predicates and result controls for keyed-mode validation.
func changedGetJobSearchFlags(cmd *cobra.Command) []string {
	if cmd == nil {
		return nil
	}
	names := []string{
		"state",
		"type",
		"element-instance-key",
		"element-id",
		"worker",
		"retries",
		"kind",
		"listener-event-type",
		"batch-size",
		"limit",
		"total",
	}
	changed := make([]string, 0, len(names))
	for _, name := range names {
		if cmd.Flags().Changed(name) {
			changed = append(changed, "--"+name)
		}
	}
	return changed
}
