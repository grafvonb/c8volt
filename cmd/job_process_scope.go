// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"strconv"
	"strings"

	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/internal/services/incidentfilter"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// jobProcessScopeFlags owns process selectors for one command.
type jobProcessScopeFlags struct {
	flags                     *pflag.FlagSet
	keys                      []string
	state                     string
	start, end                piDateRange
	filter                    process.ProcessInstanceFilter
	local                     process.ProcessInstanceSearchLocalFilters
	varExists, vars, varLikes []string
}

// registerJobProcessScopeFlags attaches membership selectors without exposing instance output or discovery controls.
func registerJobProcessScopeFlags(cmd *cobra.Command) *jobProcessScopeFlags {
	fs := pflag.NewFlagSet("job process scope", pflag.ContinueOnError)
	scope := &jobProcessScopeFlags{flags: fs}
	filter, local := &scope.filter, &scope.local
	fs.StringArrayVar(&scope.keys, "pi-key", nil, "process instance key to filter jobs (repeat or separate keys with commas)")
	fs.StringVarP(&filter.BpmnProcessId, "bpmn-process-id", "b", "", "BPMN process ID to filter jobs")
	fs.StringVar(&filter.ProcessDefinitionKey, "pd-key", "", "process definition key (exclusive with --bpmn-process-id, --pd-version, and --pd-version-tag)")
	fs.Int32Var(&filter.ProcessVersion, "pd-version", 0, "process definition version (requires --bpmn-process-id)")
	fs.StringVar(&filter.ProcessVersionTag, "pd-version-tag", "", "process definition version tag (requires --bpmn-process-id)")
	fs.StringVar(&scope.state, "pi-state", "all", "process instance state: all, active, suspended (Camunda 8.10+), completed, canceled, terminated")
	fs.String("bid", "", "exact process instance business ID (Camunda 8.10+)")
	fs.StringVar(&filter.ParentKey, "parent-key", "", "parent process instance key to filter owning instances")
	fs.BoolVar(&local.RootsOnly, "roots-only", false, "require root process instances")
	fs.BoolVar(&local.ChildrenOnly, "children-only", false, "require child process instances")
	fs.BoolVar(&local.OrphanChildrenOnly, "orphan-children-only", false, "require child process instances with missing parents")
	fs.BoolVar(&local.IncidentsOnly, "incidents-only", false, "require process instances with incidents")
	fs.BoolVar(&local.DirectIncidentsOnly, "direct-incidents-only", false, "require process instances with direct active incidents")
	fs.BoolVar(&local.NoIncidentsOnly, "no-incidents-only", false, "require process instances without incidents")
	fs.StringVar(&local.IncidentErrorType, "incident-error-type", "", "case-insensitive incident error type (requires --direct-incidents-only)")
	fs.StringVar(&local.IncidentErrorMessage, "incident-error-message", "", "case-insensitive incident error message substring (requires --direct-incidents-only)")
	registerJobProcessDateFlags(fs, "start", &scope.start)
	registerJobProcessDateFlags(fs, "end", &scope.end)
	fs.StringArrayVar(&scope.varExists, "var-exists", nil, "require variable name(s) to exist (repeat or separate names with commas)")
	fs.StringArrayVar(&scope.vars, "var", nil, "require variable equality or advanced clause(s) (repeat or separate clauses with commas)")
	fs.StringArrayVar(&scope.varLikes, "var-like", nil, "require variable value pattern clause(s) (repeat or separate clauses with commas)")
	cmd.Flags().AddFlagSet(fs)
	return scope
}

// registerJobProcessDateFlags keeps the start and end range flag meanings aligned.
func registerJobProcessDateFlags(fs *pflag.FlagSet, field string, dates *piDateRange) {
	prefix := field + "-date-"
	fs.StringVar(&dates.after, prefix+"after", "", "require process instance "+field+" date >= YYYY-MM-DD")
	fs.StringVar(&dates.before, prefix+"before", "", "require process instance "+field+" date <= YYYY-MM-DD")
	fs.IntVar(&dates.older, prefix+"older-days", -1, "require process instance "+field+" date at least N days ago")
	fs.IntVar(&dates.newer, prefix+"newer-days", -1, "require process instance "+field+" date at most N days ago (0 means today)")
}

// changed records explicit scope flags for job-key and action conflict validation.
func (s *jobProcessScopeFlags) changed() []string {
	var names []string
	s.flags.VisitAll(func(flag *pflag.Flag) {
		if flag.Changed {
			names = append(names, "--"+flag.Name)
		}
	})
	return names
}

// parse builds one typed scope while leaving route selection and version checks to the service.
func (s *jobProcessScopeFlags) parse(cmd *cobra.Command) (*job.ProcessScopeRequest, error) {
	if len(s.changed()) == 0 {
		return nil, nil
	}
	filter, local := s.filter, s.local
	if err := validateSearchBusinessIDFlag(cmd); err != nil {
		return nil, err
	}
	filter.BusinessId = searchBusinessIDFlag(cmd)
	if err := s.validateDefinitionAndParent(filter); err != nil {
		return nil, err
	}
	state, ok := process.ParseState(s.state)
	if !ok || state == process.StateAbsent {
		return nil, invalidFlagValuef("invalid value for --pi-state: %q, expected all, active, suspended, completed, canceled, or terminated", s.state)
	}
	if state != process.StateAll {
		filter.State = state
	}

	if err := s.validateExplicitDates(); err != nil {
		return nil, err
	}
	now := relativeDayNow()
	var err error
	filter.StartDateAfter, filter.StartDateBefore, err = s.start.resolve("start-date", now)
	if err != nil {
		return nil, err
	}
	filter.EndDateAfter, filter.EndDateBefore, err = s.end.resolve("end-date", now)
	if err != nil {
		return nil, err
	}
	filter.VariableFilters, err = parseVariableFilters(s.varExists, s.vars, s.varLikes)
	if err != nil {
		return nil, err
	}
	if err := validatePISearchModes(local); err != nil {
		return nil, err
	}
	if !local.DirectIncidentsOnly {
		for _, flag := range []string{"incident-error-type", "incident-error-message"} {
			if s.flags.Changed(flag) {
				return nil, missingDependentFlagsf("--%s requires --direct-incidents-only", flag)
			}
		}
	} else {
		if err := validatePIIncidentErrorTypeFlag(local.IncidentErrorType); err != nil {
			return nil, err
		}
		local.IncidentState = "ACTIVE"
		local.IncidentErrorType, _ = incidentfilter.NormalizeErrorType(local.IncidentErrorType)
	}
	switch {
	case local.ChildrenOnly:
		filter.HasParent = new(true)
	case local.RootsOnly:
		filter.HasParent = new(false)
	}
	switch {
	case local.IncidentsOnly:
		filter.HasIncident = new(true)
	case local.NoIncidentsOnly:
		filter.HasIncident = new(false)
	}
	hasSearch := filter.BpmnProcessId != "" || filter.ProcessDefinitionKey != "" || filter.State != "" ||
		filter.BusinessId != nil || filter.ParentKey != "" || filter.HasParent != nil || filter.HasIncident != nil ||
		local.OrphanChildrenOnly || local.DirectIncidentsOnly || len(filter.VariableFilters.Clauses) != 0 ||
		filter.StartDateAfter != "" || filter.StartDateBefore != "" || filter.EndDateAfter != "" || filter.EndDateBefore != ""
	if s.flags.Changed("pi-key") {
		if hasSearch {
			return nil, mutuallyExclusiveFlagsf("--pi-key cannot be combined with process search filters")
		}
		keys, err := parseJobProcessKeys(s.keys)
		if err != nil {
			return nil, err
		}
		return &job.ProcessScopeRequest{Keys: keys}, nil
	}
	if !hasSearch {
		return nil, nil
	}
	return &job.ProcessScopeRequest{Search: &job.ProcessScopeSearch{Filter: filter, LocalFilters: local}}, nil
}

// validateDefinitionAndParent rejects missing or malformed explicit criteria before discovery.
func (s *jobProcessScopeFlags) validateDefinitionAndParent(filter process.ProcessInstanceFilter) error {
	for _, name := range []string{"bpmn-process-id", "pd-version-tag", "pd-key", "parent-key"} {
		value, _ := s.flags.GetString(name)
		if s.flags.Changed(name) && strings.TrimSpace(value) == "" {
			return invalidFlagValuef("--%s must not be blank", name)
		}
	}
	if s.flags.Changed("pd-version") && filter.ProcessVersion <= 0 {
		return invalidFlagValuef("--pd-version must be positive")
	}
	if err := validatePIProcessDefinitionFilter(filter); err != nil {
		return err
	}
	for _, pair := range [][2]string{{"pd-key", filter.ProcessDefinitionKey}, {"parent-key", filter.ParentKey}} {
		key := strings.TrimSpace(pair[1])
		if key == "" {
			continue
		}
		number, err := strconv.ParseInt(key, 10, 64)
		if err != nil || number <= 0 || key[0] == '+' {
			return invalidFlagValuef("--%s value %q is not a valid key", pair[0], pair[1])
		}
	}
	return nil
}

// validateExplicitDates distinguishes omitted bounds from explicit empty or negative values.
func (s *jobProcessScopeFlags) validateExplicitDates() error {
	for _, family := range []string{"start-date", "end-date"} {
		for _, suffix := range []string{"-after", "-before"} {
			name := family + suffix
			value, _ := s.flags.GetString(name)
			if s.flags.Changed(name) && value == "" {
				return invalidFlagValuef("invalid value for --%s: expected YYYY-MM-DD", name)
			}
		}
		for _, suffix := range []string{"-older-days", "-newer-days"} {
			name := family + suffix
			value, _ := s.flags.GetInt(name)
			if s.flags.Changed(name) && value < 0 {
				return invalidFlagValuef("invalid value for --%s: %d, expected non-negative integer", name, value)
			}
		}
	}
	return nil
}

// parseJobProcessKeys keeps the legacy key grammar and deduplicates normalized identities in input order.
func parseJobProcessKeys(values []string) ([]string, error) {
	var keys []string
	for _, value := range values {
		for part := range strings.SplitSeq(value, ",") {
			key := strings.TrimSpace(part)
			if ok, _, _ := validateKeys([]string{key}); !ok || key == "0000000000000000" {
				return nil, invalidFlagValuef("--pi-key value %q is not a valid key", part)
			}
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil, invalidFlagValuef("--pi-key requires at least one key")
	}
	return toolx.UniqueSlice(keys), nil
}
