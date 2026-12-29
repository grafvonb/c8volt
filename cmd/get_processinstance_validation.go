// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"strings"
	"time"

	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/consts"
	"github.com/grafvonb/c8volt/internal/services/incidentfilter"
	"github.com/spf13/cobra"
)

var relativeDayNow = func() time.Time {
	return time.Now().UTC()
}

// validatePIKeyedModeDateFilters keeps date selectors scoped to search mode,
// where they can be represented in Operate filters. Direct keyed lookup must
// remain an exact-key operation with no hidden post-filtering.
func validatePIKeyedModeDateFilters(keyCount int) error {
	if keyCount > 0 && (hasPIDateFilterFlags() || hasPIRelativeDayFilterFlags()) {
		return mutuallyExclusiveFlagsf("date filters are only supported for list/search usage and cannot be combined with --key")
	}
	return nil
}

// validatePISearchFlags performs command-level validation that depends on the
// combined flag state. It catches invalid values, unsupported flag combinations,
// date-range mistakes, and selector dependencies before the command creates
// remote requests.
func validatePISearchFlags(cmds ...*cobra.Command) error {
	var cmd *cobra.Command
	if len(cmds) > 0 {
		cmd = cmds[0]
	}
	if err := validateSearchBusinessIDFlag(cmd); err != nil {
		return err
	}
	if flagGetPISize <= 0 || flagGetPISize > consts.MaxPISearchSize {
		return invalidFlagValuef("invalid value for --batch-size: %d, expected positive integer up to %d", flagGetPISize, consts.MaxPISearchSize)
	}
	if flagGetPILimit < 0 || (flagGetPILimit == 0 && isPILimitFlagChanged(cmd)) {
		return invalidFlagValuef("--limit must be positive integer")
	}
	if flagGetPIState != "" && flagGetPIState != "all" {
		if _, ok := process.ParseState(flagGetPIState); !ok {
			return invalidFlagValuef("invalid value for --state: %q, valid values are: %s; suspended requires Camunda 8.10", flagGetPIState, process.ValidStateStrings())
		}
	}
	if flagGetPITotal {
		switch {
		case flagGetPILimit > 0:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --limit")
		case flagViewAsJson:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --json")
		case flagViewKeysOnly:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --keys-only")
		case flagGetPIWithIncidents:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --with-incidents")
		case flagGetPIWithVars:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --with-vars")
		case flagGetPIWithElements:
			return mutuallyExclusiveFlagsf("--total cannot be combined with --with-elements")
		}
	}
	if flagGetPIWithListeners {
		if !flagGetPIWithElements {
			return missingDependentFlagsf("--with-listeners requires --with-elements")
		}
		if flagViewKeysOnly {
			return mutuallyExclusiveFlagsf("--with-listeners cannot be combined with --keys-only")
		}
	}
	if flagGetPIWithElements && flagViewKeysOnly {
		return mutuallyExclusiveFlagsf("--keys-only cannot be combined with --with-elements")
	}
	if flagGetPIIncidentMessageLimit < 0 {
		return invalidFlagValuef("invalid value for --incident-message-limit: %d, expected non-negative integer", flagGetPIIncidentMessageLimit)
	}
	if err := validatePIIncidentStateFlag(flagGetPIIncidentState); err != nil {
		return err
	}
	if err := validatePIIncidentErrorTypeFlag(flagGetPIIncidentErrorType); err != nil {
		return err
	}
	if isPIIncidentMessageLimitFlagChanged(cmd) && !flagGetPIWithIncidents {
		return missingDependentFlagsf("--incident-message-limit requires --with-incidents")
	}
	if flagGetPIVarValueLimit < 0 {
		return invalidFlagValuef("invalid value for --var-value-limit: %d, expected non-negative integer", flagGetPIVarValueLimit)
	}
	if isPIVarValueLimitFlagChanged(cmd) && !flagGetPIWithVars {
		return missingDependentFlagsf("--var-value-limit requires --with-vars")
	}
	if _, err := parsePIVariableFilters(); err != nil {
		return err
	}
	filter := process.ProcessInstanceFilter{
		BpmnProcessId: flagGetPIBpmnProcessID, ProcessDefinitionKey: flagGetPIProcessDefinitionKey,
		ProcessVersion: flagGetPIProcessVersion, ProcessVersionTag: flagGetPIProcessVersionTag,
	}
	if err := validatePIProcessDefinitionFilter(filter); err != nil {
		return err
	}
	now := relativeDayNow()
	start := piDateRange{after: flagGetPIStartDateAfter, before: flagGetPIStartDateBefore, newer: flagGetPIStartBeforeDays, older: flagGetPIStartAfterDays}
	if _, _, err := start.resolve("start-date", now); err != nil {
		return err
	}
	end := piDateRange{after: flagGetPIEndDateAfter, before: flagGetPIEndDateBefore, newer: flagGetPIEndBeforeDays, older: flagGetPIEndAfterDays}
	if _, _, err := end.resolve("end-date", now); err != nil {
		return err
	}
	return validatePISearchModes(process.ProcessInstanceSearchLocalFilters{
		ChildrenOnly: flagGetPIChildrenOnly, RootsOnly: flagGetPIRootsOnly,
		IncidentsOnly: flagGetPIIncidentsOnly, DirectIncidentsOnly: flagGetPIDirectIncidentsOnly, NoIncidentsOnly: flagGetPINoIncidentsOnly,
	})
}

// isPILimitFlagChanged distinguishes an omitted --limit from an explicit zero,
// which should be rejected because the flag is defined as a positive boundary.
func isPILimitFlagChanged(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Flags().Changed("limit")
}

// isPIIncidentMessageLimitFlagChanged detects whether the incident truncation
// flag was supplied so validation can require --with-incidents only when the
// operator actually requested that dependent behavior.
func isPIIncidentMessageLimitFlagChanged(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Flags().Changed("incident-message-limit")
}

func isPIIncidentStateFlagChanged(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Flags().Changed("incident-state")
}

func isPIIncidentErrorTypeFlagChanged(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Flags().Changed("incident-error-type")
}

func isPIIncidentErrorMessageFlagChanged(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Flags().Changed("incident-error-message")
}

func validatePIIncidentStateFlag(value string) error {
	if strings.TrimSpace(value) == "" {
		return invalidFlagValuef("invalid value for --incident-state: %q, valid values are: %s", value, incidentfilter.ValidStatesString())
	}
	if _, ok := incidentfilter.NormalizeState(value); ok {
		return nil
	}
	return invalidFlagValuef("invalid value for --incident-state: %q, valid values are: %s", value, incidentfilter.ValidStatesString())
}

func validatePIIncidentErrorTypeFlag(value string) error {
	if _, ok := incidentfilter.NormalizeErrorType(value); ok {
		return nil
	}
	return invalidFlagValuef("invalid value for --incident-error-type: %q", value)
}

func hasPIIncidentDetailFilters() bool {
	return strings.TrimSpace(flagGetPIIncidentErrorType) != "" ||
		strings.TrimSpace(flagGetPIIncidentErrorMessage) != ""
}

func validatePIIncidentDetailFilterUsage(cmd *cobra.Command, keyCount int) error {
	if keyCount > 0 {
		if isPIIncidentStateFlagChanged(cmd) && !flagGetPIWithIncidents {
			return missingDependentFlagsf("--incident-state requires --with-incidents for keyed process-instance lookup")
		}
		if isPIIncidentErrorTypeFlagChanged(cmd) && !flagGetPIWithIncidents {
			return missingDependentFlagsf("--incident-error-type requires --with-incidents for keyed process-instance lookup")
		}
		if isPIIncidentErrorMessageFlagChanged(cmd) && !flagGetPIWithIncidents {
			return missingDependentFlagsf("--incident-error-message requires --with-incidents for keyed process-instance lookup")
		}
		return nil
	}
	if isPIIncidentStateFlagChanged(cmd) && !flagGetPIDirectIncidentsOnly {
		return missingDependentFlagsf("--incident-state requires --direct-incidents-only for list/search process-instance filtering")
	}
	if isPIIncidentErrorTypeFlagChanged(cmd) && !flagGetPIDirectIncidentsOnly {
		return missingDependentFlagsf("--incident-error-type requires --direct-incidents-only for list/search process-instance filtering")
	}
	if isPIIncidentErrorMessageFlagChanged(cmd) && !flagGetPIDirectIncidentsOnly {
		return missingDependentFlagsf("--incident-error-message requires --direct-incidents-only for list/search process-instance filtering")
	}
	return nil
}

// isPIVarValueLimitFlagChanged detects whether variable truncation was supplied
// so validation can reject a dangling --var-value-limit without --with-vars.
func isPIVarValueLimitFlagChanged(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Flags().Changed("var-value-limit")
}

// validatePIKeyedModeLimit prevents --limit from implying that direct keyed
// lookup is a search. Multiple --key values already define the exact requested
// set, so a second local cap would be ambiguous.
func validatePIKeyedModeLimit(keyCount int) error {
	if keyCount > 0 && flagGetPILimit > 0 {
		return mutuallyExclusiveFlagsf("--limit cannot be combined with --key")
	}
	return nil
}

// validatePIWithIncidentsUsage keeps incident enrichment out of modes that cannot attach details unambiguously.
func validatePIWithIncidentsUsage(cmd *cobra.Command, keyCount int, filterFlagsSet bool) error {
	if !flagGetPIWithIncidents {
		return nil
	}
	if keyCount > 0 && (filterFlagsSet || flagGetPIRootsOnly || flagGetPIChildrenOnly || flagGetPIOrphanChildrenOnly || flagGetPIIncidentsOnly || flagGetPIDirectIncidentsOnly || flagGetPINoIncidentsOnly || flagGetPITotal) {
		return mutuallyExclusiveFlagsf("--with-incidents cannot be combined with search-mode filters")
	}
	return nil
}

// validatePIWithVarsUsage keeps variable enrichment out of keyed/filter combinations that cannot attach details unambiguously.
func validatePIWithVarsUsage(keyCount int, filterFlagsSet bool) error {
	if !flagGetPIWithVars {
		return nil
	}
	if keyCount > 0 && (filterFlagsSet || flagGetPIRootsOnly || flagGetPIChildrenOnly || flagGetPIOrphanChildrenOnly || flagGetPIIncidentsOnly || flagGetPIDirectIncidentsOnly || flagGetPINoIncidentsOnly || flagGetPITotal) {
		return mutuallyExclusiveFlagsf("--with-vars cannot be combined with search-mode filters")
	}
	return nil
}

// validatePIWithElementsUsage keeps element enrichment out of keyed/filter combinations that cannot attach details unambiguously.
func validatePIWithElementsUsage(keyCount int, filterFlagsSet bool) error {
	if !flagGetPIWithElements {
		return nil
	}
	if keyCount > 0 && (filterFlagsSet || flagGetPIRootsOnly || flagGetPIChildrenOnly || flagGetPIOrphanChildrenOnly || flagGetPIIncidentsOnly || flagGetPIDirectIncidentsOnly || flagGetPINoIncidentsOnly || flagGetPITotal) {
		return mutuallyExclusiveFlagsf("--with-elements cannot be combined with search-mode filters")
	}
	return nil
}

// validatePIProcessDefinitionFilter preserves the shared definition flag dependencies.
func validatePIProcessDefinitionFilter(filter process.ProcessInstanceFilter) error {
	hasVersion := filter.ProcessVersion != 0 || filter.ProcessVersionTag != ""
	if filter.ProcessDefinitionKey != "" && (filter.BpmnProcessId != "" || hasVersion) {
		return mutuallyExclusiveFlagsf("--pd-key is mutually exclusive with --bpmn-process-id, --pd-version, and --pd-version-tag")
	}
	if filter.BpmnProcessId == "" && hasVersion {
		return missingDependentFlagsf("--pd-version and --pd-version-tag require --bpmn-process-id to be set")
	}
	return nil
}

// validatePISearchModes rejects mutually exclusive relationship or incident selections.
func validatePISearchModes(local process.ProcessInstanceSearchLocalFilters) error {
	if local.ChildrenOnly && local.RootsOnly {
		return forbiddenFlagCombinationf("using both --children-only and --roots-only filters returns does not make sense")
	}
	if (local.IncidentsOnly && (local.DirectIncidentsOnly || local.NoIncidentsOnly)) || (local.DirectIncidentsOnly && local.NoIncidentsOnly) {
		return forbiddenFlagCombinationf("using --incidents-only, --direct-incidents-only, and --no-incidents-only together does not make sense")
	}
	return nil
}

// useInvalidInputFlagErrors maps Cobra flag parsing failures into the command's
// invalid-input error class so bad flag syntax follows the same exit behavior as
// semantic validation failures.
func useInvalidInputFlagErrors(cmd *cobra.Command) {
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return silenceUsageForError(cmd, migrationFlagError(cmd, err))
	})
}

// piDateRange holds alternate absolute and relative bounds for one date field.
type piDateRange struct {
	after, before string
	newer, older  int
}

// resolve validates both styles and resolves relative bounds against one UTC day.
func (r piDateRange) resolve(family string, now time.Time) (string, string, error) {
	afterFlag, beforeFlag := "--"+family+"-after", "--"+family+"-before"
	newerFlag, olderFlag := "--"+family+"-newer-days", "--"+family+"-older-days"
	if err := validatePIDateFlag(afterFlag, r.after); err != nil {
		return "", "", err
	}
	if err := validatePIDateFlag(beforeFlag, r.before); err != nil {
		return "", "", err
	}
	if err := validatePIRelativeDayFlag(olderFlag, r.older); err != nil {
		return "", "", err
	}
	if err := validatePIRelativeDayFlag(newerFlag, r.newer); err != nil {
		return "", "", err
	}
	if (r.after != "" || r.before != "") && (r.newer >= 0 || r.older >= 0) {
		return "", "", mutuallyExclusiveFlagsf("%s absolute and relative day filters cannot be combined", family)
	}
	after, before := r.after, r.before
	if r.newer >= 0 {
		afterFlag = newerFlag
		after = now.AddDate(0, 0, -r.newer).Format(time.DateOnly)
	}
	if r.older >= 0 {
		beforeFlag = olderFlag
		before = now.AddDate(0, 0, -r.older).Format(time.DateOnly)
	}
	if err := validatePIDateRange(afterFlag, after, beforeFlag, before); err != nil {
		return "", "", err
	}
	return after, before, nil
}

// validatePIDateFlag enforces the YYYY-MM-DD contract accepted by Operate date
// filters before the value is embedded in a search request.
func validatePIDateFlag(flagName, value string) error {
	if value == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return invalidFlagValuef("invalid value for %s: %q, expected YYYY-MM-DD", flagName, value)
	}
	return nil
}

// validatePIRelativeDayFlag accepts the internal unset sentinel while rejecting
// negative operator values. Zero is valid and means the current UTC day.
func validatePIRelativeDayFlag(flagName string, value int) error {
	if value < 0 {
		if value == -1 {
			return nil
		}
		return invalidFlagValuef("invalid value for %s: %d, expected non-negative integer", flagName, value)
	}
	return nil
}

// validatePIDateRange protects lower/upper date pairs from being reversed after
// absolute values or resolved relative-day values have been normalized.
func validatePIDateRange(afterFlag, afterValue, beforeFlag, beforeValue string) error {
	if afterValue == "" || beforeValue == "" {
		return nil
	}

	after, err := time.Parse(time.DateOnly, afterValue)
	if err != nil {
		return err
	}
	before, err := time.Parse(time.DateOnly, beforeValue)
	if err != nil {
		return err
	}
	if after.After(before) {
		return invalidFlagValuef("invalid range for %s and %s: %q is later than %q", afterFlag, beforeFlag, afterValue, beforeValue)
	}
	return nil
}

// pickPIDateBound chooses an explicit absolute lower bound when provided, or
// derives one from a relative-day selector. An unset relative selector leaves the
// bound empty so the service omits it.
func pickPIDateBound(absolute string, relativeDays int) string {
	if absolute != "" {
		return absolute
	}
	if relativeDays < 0 {
		return ""
	}
	return derivePIDateBound(relativeDays)
}

// pickPIDateUpperBound mirrors pickPIDateBound for upper bounds. It exists as a
// separate function so future end-of-day behavior can change without touching
// lower-bound resolution.
func pickPIDateUpperBound(absolute string, relativeDays int) string {
	if absolute != "" {
		return absolute
	}
	if relativeDays < 0 {
		return ""
	}
	return derivePIUpperDateBound(relativeDays)
}

// derivePIDateBound converts a relative age in days to the concrete date string
// passed to Operate for lower-bound comparisons.
func derivePIDateBound(relativeDays int) string {
	return relativeDayNow().AddDate(0, 0, -relativeDays).Format(time.DateOnly)
}

// derivePIUpperDateBound converts a relative age in days to the concrete date
// string passed to Operate for upper-bound comparisons.
func derivePIUpperDateBound(relativeDays int) string {
	return relativeDayNow().AddDate(0, 0, -relativeDays).Format(time.DateOnly)
}
