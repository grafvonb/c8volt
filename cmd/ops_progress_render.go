// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/grafvonb/c8volt/c8volt/ops"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/spf13/cobra"
)

// formatOpsTotalCertainty renders a resource count without implying unavailable or approximate totals are exact.
func formatOpsTotalCertainty(total *int64, kind ops.TotalCertainty, resource string) string {
	label := strings.TrimSpace(resource)
	if label == "" {
		label = "resource(s)"
	}
	switch kind {
	case ops.TotalCertaintyExact:
		if total != nil {
			return fmt.Sprintf("%d %s", *total, label)
		}
	case ops.TotalCertaintyLowerBound:
		if total != nil {
			return fmt.Sprintf("%d+ %s", *total, label)
		}
	case ops.TotalCertaintyEstimated:
		if total != nil {
			return fmt.Sprintf("about %d %s", *total, label)
		}
	}
	return fmt.Sprintf("unknown %s", label)
}

// formatOpsPageCount renders page context only when the workflow has usable page metadata.
func formatOpsPageCount(current int, pageCount *int64, kind ops.PageCountKind) string {
	switch {
	case current <= 0:
		return ""
	case pageCount == nil || kind == ops.PageCountKindUnknown:
		return fmt.Sprintf("page %d", current)
	case kind == ops.PageCountKindEstimated:
		return fmt.Sprintf("page %d/~%d", current, *pageCount)
	default:
		return fmt.Sprintf("page %d/%d", current, *pageCount)
	}
}

// formatOpsPageProgress renders compact discovery progress for human activity updates.
func formatOpsPageProgress(progress ops.PageProgress, resource string) string {
	parts := []string{strings.TrimSpace(progress.Phase)}
	pageText := formatOpsPageCount(progress.CurrentPage, progress.PageCount, progress.PageCountKind)
	if pageText != "" {
		parts = append(parts, pageText)
	}
	seenTotal := progress.PageCount
	if progress.Seen > 0 {
		parts = append(parts, fmt.Sprintf("%d seen", progress.Seen))
	}
	if progress.Selected > 0 && progress.Selected != progress.Seen {
		parts = append(parts, fmt.Sprintf("%d selected", progress.Selected))
	}
	if progress.LimitReached {
		parts = append(parts, "user-limited")
	}
	if len(parts) == 1 && seenTotal == nil && resource != "" {
		parts = append(parts, strings.TrimSpace(resource))
	}
	return strings.Join(nonEmptyOpsProgressParts(parts), ", ")
}

// formatOpsPreflightScope renders compact preflight lines before expensive ops-scale work begins.
func formatOpsPreflightScope(scope ops.PreflightScope) []string {
	rendered := formatOpsPreflightScopeLines(scope)
	lines := make([]string, 0, len(rendered))
	for _, line := range rendered {
		lines = append(lines, line.Text)
	}
	return lines
}

type opsPreflightRenderedLine struct {
	Text string
	Warn bool
}

func formatOpsPreflightScopeLines(scope ops.PreflightScope) []opsPreflightRenderedLine {
	resource := opsPreflightResourceLabelsFor(scope.CoreResource)
	count := formatOpsPreflightTotal(scope.Total, scope.TotalKind, resource)
	selector := strings.TrimSpace(scope.SelectorSummary)
	if selector == "" {
		selector = "selected scope"
	}
	label := opsPreflightLabel(scope)
	scopeText := fmt.Sprintf("%s scope: %s matched %s", label, selector, count)
	if opsPreflightSelectorRedundant(label, selector) {
		scopeText = fmt.Sprintf("%s scope: matched %s", label, count)
	}
	parts := []string{scopeText}
	if scope.PageSize > 0 {
		parts = append(parts, fmt.Sprintf("page size: %d", scope.PageSize))
	}
	if pageText := formatOpsPreflightPageContext(scope.PageCount, scope.PageCountKind); pageText != "" {
		parts = append(parts, pageText)
	}
	lines := []opsPreflightRenderedLine{{Text: strings.Join(nonEmptyOpsProgressParts(parts), "; ")}}
	consequence := formatOpsConsequenceSummary(scope.ConsequenceSummary)
	if consequence != "" {
		warn := opsPreflightConsequenceShouldWarn(scope.ConsequenceSummary)
		lines = append(lines, opsPreflightRenderedLine{
			Text: formatOpsConsequenceLine(label, consequence, scope.ConsequenceSummary, warn),
			Warn: warn,
		})
	}
	return lines
}

func opsPreflightLabel(scope ops.PreflightScope) string {
	command := strings.ToLower(strings.TrimSpace(scope.Command))
	selector := strings.ToLower(strings.TrimSpace(scope.SelectorSummary))
	switch {
	case strings.Contains(command, "slow-process-instances"):
		return "slow analysis"
	case strings.Contains(command, "process-instances-with-incidents") || strings.Contains(selector, "process-instances-with-incidents"):
		return "incident purge"
	case strings.Contains(command, "orphan-process-instances") || strings.Contains(selector, "orphan-process-instances"):
		return "orphan purge"
	case strings.Contains(command, "retention-policy") || strings.Contains(selector, "retention-policy"):
		return "retention cleanup"
	case strings.Contains(command, "all-process-definitions") || strings.Contains(selector, "all-process-definitions"):
		return "process-definition purge"
	case strings.Contains(command, "repair incident") || selector == "incident repair":
		return "incident repair"
	case strings.Contains(command, "repair process-instance") || selector == "process-instance repair":
		return "process-instance repair"
	case strings.Contains(command, "get process-instance"):
		return "process-instance search"
	case strings.Contains(command, "get incident"):
		return "incident search"
	case strings.Contains(command, "get job"):
		return "job search"
	case strings.Contains(command, "get element"):
		return "element search"
	case strings.Contains(command, "get process-definition"):
		return "process-definition search"
	case strings.Contains(selector, "cancel"):
		return "process-instance cancel"
	case strings.Contains(selector, "delete"):
		return "process-instance delete"
	case strings.Contains(selector, "mutation"):
		return "process-instance mutation"
	default:
		label := strings.TrimSpace(scope.Command)
		if label == "" {
			label = strings.TrimSpace(scope.SelectorSummary)
		}
		if label == "" {
			label = "scope check"
		}
		return strings.TrimSpace(label)
	}
}

func opsPreflightSelectorRedundant(label string, selector string) bool {
	label = opsPreflightComparableLabel(label)
	selector = opsPreflightComparableLabel(selector)
	if label == "" || selector == "" {
		return false
	}
	if label == "processdefinitionpurge" && selector == "allprocessdefinitionspurge" {
		return true
	}
	return label == selector ||
		strings.Contains(selector, label) ||
		strings.Contains(label, selector)
}

func opsPreflightComparableLabel(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer("-", "", "_", "", " ", "")
	return replacer.Replace(value)
}

func formatOpsConsequenceLine(label string, consequence string, summary ops.ConsequenceSummary, warn bool) string {
	if warn {
		risk := strings.ToLower(strings.TrimSpace(summary.RiskSummary))
		work := strings.TrimSpace(summary.WorkSummary)
		if work == "" {
			work = consequence
		}
		switch {
		case strings.Contains(risk, "expensive"):
			return fmt.Sprintf("%s is expensive: %s", label, work)
		case strings.Contains(risk, "irreversible"):
			return fmt.Sprintf("%s is irreversible: %s", label, work)
		case strings.Contains(risk, "repair"):
			return fmt.Sprintf("%s changes state: %s", label, work)
		case strings.Contains(risk, "destructive") || strings.Contains(risk, "delete") || strings.Contains(risk, "purge") || strings.Contains(risk, "mutation"):
			return fmt.Sprintf("%s is destructive: %s", label, work)
		}
	}
	return fmt.Sprintf("%s: %s", label, consequence)
}

func opsPreflightConsequenceShouldWarn(summary ops.ConsequenceSummary) bool {
	risk := strings.ToLower(strings.TrimSpace(summary.RiskSummary))
	return strings.Contains(risk, "expensive") ||
		strings.Contains(risk, "destructive") ||
		strings.Contains(risk, "delete") ||
		strings.Contains(risk, "purge") ||
		strings.Contains(risk, "repair") ||
		strings.Contains(risk, "mutation") ||
		strings.Contains(risk, "irreversible")
}

func printOpsPreflightLines(cmd *cobra.Command, scope ops.PreflightScope) {
	if cmd == nil {
		return
	}
	for _, line := range formatOpsPreflightScopeLines(scope) {
		printOpsDurableLine(cmd, line.Text, line.Warn)
	}
}

func printOpsDurableLine(cmd *cobra.Command, line string, warn bool) {
	if cmd == nil || strings.TrimSpace(line) == "" {
		return
	}
	if log, err := logging.FromContext(cmd.Context()); err == nil {
		if warn {
			log.Warn(line)
		} else {
			log.Info(line)
		}
		return
	}
	fmt.Fprintln(cmd.ErrOrStderr(), line)
}

// printOpsDurableLineDirect bypasses logger level filtering for progress
// warnings whose mode contract requires stderr visibility.
func printOpsDurableLineDirect(cmd *cobra.Command, line string) {
	if cmd == nil || strings.TrimSpace(line) == "" {
		return
	}
	fmt.Fprintln(cmd.ErrOrStderr(), line)
}

type opsPreflightResourceLabels struct {
	Singular string
	Plural   string
}

func opsPreflightResourceLabelsFor(coreResource string) opsPreflightResourceLabels {
	switch strings.TrimSpace(coreResource) {
	case "", "process_instance":
		return opsPreflightResourceLabels{Singular: "process instance", Plural: "process instances"}
	case "process_definition":
		return opsPreflightResourceLabels{Singular: "process definition", Plural: "process definitions"}
	case "incident":
		return opsPreflightResourceLabels{Singular: "incident", Plural: "incidents"}
	case "job":
		return opsPreflightResourceLabels{Singular: "job", Plural: "jobs"}
	case "element":
		return opsPreflightResourceLabels{Singular: "element", Plural: "elements"}
	default:
		label := strings.ReplaceAll(strings.TrimSpace(coreResource), "_", " ")
		if label == "" {
			label = "resource"
		}
		return opsPreflightResourceLabels{Singular: label, Plural: label + "s"}
	}
}

func formatOpsPreflightTotal(total *int64, kind ops.TotalCertainty, resource opsPreflightResourceLabels) string {
	plural := strings.TrimSpace(resource.Plural)
	if plural == "" {
		plural = "resources"
	}
	singular := strings.TrimSpace(resource.Singular)
	if singular == "" {
		singular = strings.TrimSuffix(plural, "s")
	}
	switch kind {
	case ops.TotalCertaintyExact:
		if total != nil {
			switch *total {
			case 0:
				return "no " + plural
			case 1:
				return "1 " + singular
			default:
				return fmt.Sprintf("%d %s", *total, plural)
			}
		}
	case ops.TotalCertaintyLowerBound:
		if total != nil {
			return fmt.Sprintf("at least %d %s", *total, plural)
		}
	case ops.TotalCertaintyEstimated:
		if total != nil {
			return fmt.Sprintf("about %d %s", *total, plural)
		}
	}
	return "an unknown number of " + plural
}

// formatOpsPreflightPageContext labels page count certainty without promoting lower-bound totals to exact.
func formatOpsPreflightPageContext(pageCount *int64, kind ops.PageCountKind) string {
	if pageCount == nil || kind == ops.PageCountKindUnknown {
		return ""
	}
	switch kind {
	case ops.PageCountKindEstimated:
		return fmt.Sprintf("discovery pages: at least %d", *pageCount)
	default:
		return fmt.Sprintf("discovery pages: %d", *pageCount)
	}
}

// formatOpsConsequenceSummary joins structured consequence parts into one operator-facing sentence.
func formatOpsConsequenceSummary(summary ops.ConsequenceSummary) string {
	return strings.Join(nonEmptyOpsProgressParts([]string{summary.WorkSummary, summary.RiskSummary}), "; ")
}

// formatOpsFrozenScopeProgress renders exact done/total counters and gates ETA until a remaining duration exists.
func formatOpsFrozenScopeProgress(progress ops.FrozenScopeProgress) string {
	resource := strings.TrimSpace(progress.CoreResource)
	if resource == "" {
		resource = "resource(s)"
	}
	parts := []string{
		strings.TrimSpace(progress.Phase),
		fmt.Sprintf("%d/%d %s", progress.Done, progress.Total, resource),
	}
	if progress.Elapsed > 0 {
		if progress.Total > 0 {
			parts = append(parts, fmt.Sprintf("%.1f%%", float64(progress.Done)*100/float64(progress.Total)))
		}
		parts = append(parts, fmt.Sprintf("%s elapsed", progress.Elapsed.Round(time.Second)))
	}
	if progress.Rate != nil && *progress.Rate > 0 {
		parts = append(parts, fmt.Sprintf("~%.1f/s", *progress.Rate))
	}
	if progress.ETA != nil && *progress.ETA > 0 {
		parts = append(parts, fmt.Sprintf("~%s remaining", progress.ETA.Round(time.Second)))
	}
	if progress.Errors > 0 {
		parts = append(parts, fmt.Sprintf("%d error(s)", progress.Errors))
	}
	return strings.Join(nonEmptyOpsProgressParts(parts), ", ")
}

// opsETAAllowed returns true only when ETA has enough exact-scope timing data to be useful.
func opsETAAllowed(window ops.ETASampleWindow) bool {
	return window.MinimumSamplesMet && window.Total > 0 && window.CompletedSamples > 0 && window.Elapsed > 0 && window.Remaining != nil && *window.Remaining > 0
}

// formatOpsETASampleWindow renders standalone ETA samples for workflows that emit timing facts separately from counters.
func formatOpsETASampleWindow(window ops.ETASampleWindow) string {
	if !opsETAAllowed(window) {
		return ""
	}
	parts := []string{
		strings.TrimSpace(window.Phase),
		fmt.Sprintf("%d/%d sample(s)", window.CompletedSamples, window.Total),
	}
	if window.Elapsed > 0 {
		parts = append(parts, fmt.Sprintf("%s elapsed", window.Elapsed.Round(time.Second)))
	}
	if window.Rate != nil && *window.Rate > 0 {
		parts = append(parts, fmt.Sprintf("~%.1f/s", *window.Rate))
	}
	if window.Remaining != nil && *window.Remaining > 0 {
		parts = append(parts, fmt.Sprintf("~%s remaining", window.Remaining.Round(time.Second)))
	}
	return strings.Join(nonEmptyOpsProgressParts(parts), ", ")
}

// formatOpsSemanticProgressAggregate renders completion counters without
// implying affected-count coverage when any contributing fact is unknown.
func formatOpsSemanticProgressAggregate(scope opsSemanticProgressScope, aggregate opsSemanticProgressAggregate) string {
	resource := strings.TrimSpace(scope.CoreResource)
	if resource == "" {
		resource = "resource(s)"
	}
	label := strings.TrimSpace(scope.ActivityLabel)
	if label == "" {
		label = strings.TrimSpace(scope.Phase)
	}
	if label == "" {
		label = "progress"
	}
	parts := []string{label}
	if aggregate.Total > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d %s", aggregate.Completed, aggregate.Total, resource))
	} else {
		parts = append(parts, fmt.Sprintf("%d %s completed", aggregate.Completed, resource))
	}
	if aggregate.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", aggregate.Failed))
	}
	if aggregate.AffectedValid && strings.TrimSpace(scope.AffectedResource) != "" {
		parts = append(parts, fmt.Sprintf("%s: %d", strings.TrimSpace(scope.AffectedResource), aggregate.Affected))
	}
	return strings.Join(nonEmptyOpsProgressParts(parts), ", ")
}

// formatOpsSemanticProgressCompletion renders one verbose or warning
// completion line using command-owned lifecycle wording.
func formatOpsSemanticProgressCompletion(scope opsSemanticProgressScope, aggregate opsSemanticProgressAggregate, completion ops.CompletionProgress) string {
	identity := strings.TrimSpace(completion.Identity)
	if identity == "" {
		identity = "item"
	}
	verb := opsSemanticProgressLifecycleVerb(scope, completion.Disposition)
	line := fmt.Sprintf("%s %s", identity, strings.TrimSpace(verb))
	if detail := strings.TrimSpace(completion.FailureDetail); detail != "" && (completion.Disposition == ops.CompletionDispositionFailed || completion.Disposition == ops.CompletionDispositionSkipped) {
		line += ": " + detail
	}
	return line + " (" + formatOpsSemanticProgressAggregate(scope, aggregate) + ")"
}

// opsSemanticProgressLifecycleVerb projects a wording-free disposition into
// command-owned lifecycle wording without exposing raw confirmed fallbacks.
func opsSemanticProgressLifecycleVerb(scope opsSemanticProgressScope, disposition ops.CompletionDisposition) string {
	switch disposition {
	case ops.CompletionDispositionSubmitted:
		if verb := strings.TrimSpace(scope.SubmittedVerb); verb != "" {
			return verb
		}
		return "submitted"
	case ops.CompletionDispositionFailed:
		if verb := strings.TrimSpace(scope.FailedVerb); verb != "" {
			return verb
		}
		return "failed"
	case ops.CompletionDispositionSkipped:
		if verb := strings.TrimSpace(scope.SkippedVerb); verb != "" {
			return verb
		}
		return "skipped"
	default:
		if verb := strings.TrimSpace(scope.ConfirmedVerb); verb != "" {
			return verb
		}
		return "completed"
	}
}

// nonEmptyOpsProgressParts trims empty formatter fragments before joining human progress text.
func nonEmptyOpsProgressParts(parts []string) []string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
