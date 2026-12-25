// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v810

import (
	"context"

	camunda "github.com/grafvonb/c8volt/internal/clients/camunda/v810/camunda"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/job/completion"
)

// submitBulkCompletion is the private coordinator port for a single intentional
// completion attempt. The supplied job must be the coordinator's latest recheck;
// this adapter validates payload compatibility but never re-reads or retries.
func (s *Service) submitBulkCompletion(ctx context.Context, job d.Job, payload d.CompletionPayload) (d.CompletionSubmission, error) {
	if err := d.ValidateBusinessIDAssignment(payload.SetBusinessID); err != nil {
		return d.CompletionSubmission{Status: d.CompletionSubmissionNotSubmitted}, err
	}
	if err := ctx.Err(); err != nil {
		return d.CompletionSubmission{Status: d.CompletionSubmissionNotSubmitted, Diagnostic: err.Error()}, err
	}
	if err := common.ValidateJobCompletionPayload(job, payload.Variables); err != nil {
		return d.CompletionSubmission{Status: d.CompletionSubmissionNotSubmitted, Diagnostic: err.Error()}, err
	}
	body := newCompleteJobRequestBody(d.JobWorkerOutcomeRequest{Key: job.Key, Variables: payload.Variables, SetBusinessID: payload.SetBusinessID})
	response, err := s.completeJobWithResponse(ctx, camunda.JobKey(job.Key), body)
	if response == nil {
		return common.ClassifyJobCompletionSubmission(nil, nil, err)
	}
	return common.ClassifyJobCompletionSubmission(response.HTTPResponse, response.Body, err)
}

// PrepareJobCompletionBatch delegates read-only traversal to the shared coordinator
// while retaining this adapter's key-only authorization and normalized page evidence.
func (s *Service) PrepareJobCompletionBatch(ctx context.Context, request d.CompletionRequest, opts ...services.CallOption) (d.PreparedCompletionBatch, error) {
	return completion.Prepare(ctx, request, common.EffectiveTenant(s.cfg), s.cfg.App.Backoff, completion.ReadPorts{Get: s.GetJob, Search: s.SearchJobsPage}, opts...)
}

// ExecuteJobCompletionBatch injects version-owned key reads and one-shot submission into the shared workflow.
func (s *Service) ExecuteJobCompletionBatch(ctx context.Context, batch d.PreparedCompletionBatch, wantedWorkers int, opts ...services.CallOption) (d.CompletionBatchReport, error) {
	tenant := common.EffectiveTenant(s.cfg)
	if batch.ScopeEvidence.IsCancellationListenerSubset() {
		selection := batch.Selection
		tenant = completion.PurgeCancellationListenerSearchTenant(tenant, selection.ProcessScope, selection.Filter.Kind, selection.Filter.ListenerEventType, services.ApplyCallOptions(opts))
	}
	return completion.Execute(ctx, batch, tenant, s.cfg.App.Backoff, completion.ExecutionPorts{Get: s.GetJob, Submit: s.submitBulkCompletion}, wantedWorkers, opts...)
}
