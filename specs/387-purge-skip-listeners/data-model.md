# Data model for #387 — purge cancellation listeners

[Specification](spec.md) · [Plan](plan.md) · [Interface contract](contracts/purge.md)

All state belongs to one invocation. Only the existing command result and requested audit file leave the process. Use decimal string keys throughout. Keep key namespaces separate.

## 1. Request and approval

| Fields | Representation | Invariant |
| --- | --- | --- |
| `AllProcessDefinitionsPurgeRequest.SkipListeners`, `AllProcessDefinitionsPurgeRequest.Force`, `AllProcessDefinitionsPurgeRequest.DryRun`, `AllProcessDefinitionsPurgeRequest.NoWait` | Booleans | Opt-in defaults to false. Require effective force even for a preview. Honor dry-run from either source. No-wait records only the caller's choice. |
| `AllProcessDefinitionsPurgeResult.ApprovedPlan`, `AllProcessDefinitionsPurgeRequest.ApprovedPlan` | Optional, opaque approval from successful opt-in planning | Return and consume in memory, separate from editable display fields. Omit from all serialization. |
| `AllProcessDefinitionsPurgeReport.SkipListeners`, `AllProcessDefinitionsPurgeReport.Force`, `AllProcessDefinitionsPurgeReport.DryRun`, `AllProcessDefinitionsPurgeReport.NoWait` | Booleans | Match the effective request, independent of stage overrides. |
| `AllProcessDefinitionsPurgeResult.Listeners`, `AllProcessDefinitionsPurgeReport.Listeners` | Optional `*PurgeListenerReport` | Both contain equivalent, independent copies, including when a later stage fails. Omit for existing invocations. |
| `AllProcessDefinitionsPurgeDeletionResult.HistoryStarted`, `AllProcessDefinitionsPurgeDeletionResult.HistoryStatus` | Optional history stage evidence for the opt-in path | Distinguish instance history dispatch and outcome from definition requests. A listener submission sets neither. See [audit fields](#audit-fields). |

Keep parallel version-neutral domain and public ops models. The public approval wrapper holds private copied evidence, following the in-memory scope precedent for job completion. The service validates the domain snapshot. A JSON round trip cannot create approval. Do not retain context, callbacks, credentials or mutable service options in it.

### Frozen plan

| Fields | Evidence to preserve |
| --- | --- |
| `AllProcessDefinitionsPurgeRequest.Selection`, `AllProcessDefinitionsPurgeRequest.Limit`, `AllProcessDefinitionsPurgeRequest.BatchSize` | Original definition selector and discovery controls. Only the definition selection is capped. |
| `ProcessDefinitionDiscoveryResult.DiscoveryScopeStatus`, `ProcessDefinitionDiscoveryResult.CandidateProcessDefinitionKeys`, `AllProcessDefinitionsPurgeDeletePlan.Items`, `AllProcessDefinitionsPurgeDeletePlan.TenantEvidence` | Verified discovery, ordered selection, matching deletion items and tenant evidence. |
| `ProcessInstanceMutationFamily.RootKey`, `ProcessInstanceMutationFamily.Keys`, `ProcessInstanceMutationFamily.Items` | Ordered, complete family membership from the expansion below. |
| `ProcessInstance.Key`, `ProcessInstance.ParentKey`, `ProcessInstance.ProcessDefinitionKey`, `ProcessInstance.TenantId` | Instance identity, ancestry, owning definition and tenant observed together. |

- Bind original selection, explicit key versus search semantics, effective tenant and version, limit, relevant force and bypass choices, discovery status and ordered unique definition items. Preserve any intentional limit and tenant evidence. Exclude preview-only state from the identity comparison.
- Retain the approved roots and `ProcessInstanceMutationFamily` graphs, with ordered keys, parent links, owner definition and tenant facts from the same observations used to plan cancellation. One definition can reference multiple roots. Multiple definitions can share a family. A member can belong to a definition outside the deletion list.
- Merge identical shared families once. Require every unfinished seed to be covered. Reject blank or invalid identities, partially expanded ancestry or descendants, missing items, cycles, conflicting parents or tenants, and members attached to different roots. Validate against `ValidateProcessInstanceDeletionFamilies` and the discovery evidence before cancellation.
- A present, verified empty plan differs from a missing plan. Zero candidate definitions means no work. Nonempty candidates with zero affected families permit only the ordinary definition path after checking there is still no unfinished work. Never synthesize families from counts or from an incomplete result.
- During execution refresh state on a separate copy. Only jobs can join later rounds. A new instance cannot enter the approved set or receive a listener completion. New unfinished work in a selected definition still blocks drain.

## 2. Cancellation and discovery rounds

An internal run retains the approved plan, one absolute deadline, the most recent family observations, an ordered outcome list and a job-key index. A single coordinator merges ordered worker results after each stage. Keep at most one round of page and batch data alongside the accumulated distinct outcomes.

| Fact | Representation and rule |
| --- | --- |
| Root cancellation | One logical operation per approved root. Record existing root reports and errors. A terminal precheck is not a new submission. Rejected, missing or incomplete root results stop execution. |
| Instance state | Read `ProcessInstance.State` for each approved key and record confirmed absence per existing lookup rules. `CANCELED`, `TERMINATED`, `COMPLETED` or confirmed `ABSENT` satisfy the family check. `ACTIVE` or `SUSPENDED` requires continued observation. Unknown, mismatched and unreadable results cannot pass. |
| Search selection | `CompletionSelection.Mode` is `CompletionSelectionSearch` and `CompletionSelection.InputForm` is `CompletionInputFilters`. Use `CompletionSelection.ProcessScope` with `ProcessScopeRequest.Keys` equal to the canonical approved union and no `ProcessScopeRequest.Search`. Leave `CompletionSelection.Limit` uncapped. |
| Predicates and payload | `CompletionFilter.Kind` is `TASK_LISTENER` and `CompletionFilter.ListenerEventType` is `CANCELING`. Leave `CompletionFilter.State` unrestricted. No owner-state filter, `CompletionRequest.Variables` or `CompletionRequest.SetBusinessID`. |
| Full round | Require `PreparedCompletionBatch.Status` of `CompletionPreparationComplete`, `PreparedCompletionBatch.CompletionReason` of `CompletionReasonExhausted` and false `PreparedCompletionBatch.Limited`. Verify `PreparedCompletionBatch.DiscoveryTenant`, `PreparedCompletionBatch.Selection` and immutable `PreparedCompletionBatch.ScopeEvidence` against the approved scope. Keep pending observations even for keys already handled. An incomplete round authorizes zero submissions from that round. |
| Execution subset | Derive `PreparedCompletionBatch.Candidates` in original order from unique eligible keys absent from the job-key index. Preserve original facts, rebuild `PreparedCompletionBatch.TenantIDs` in first-seen order and attach detached proof. A complete search may have pending jobs but no new candidates. |
| Drain | Fresh sum of version-aware unfinished counts across exactly the frozen definitions. A zero value is meaningful only after a successful read of every required count. |

### Listener lifecycle

Use `CompletionCandidate.Key`, `CompletionCandidate.ProcessInstanceKey` and `CompletionCandidate.TenantId` for identity and ownership. Recheck `CompletionCandidate.Kind`, `CompletionCandidate.ListenerEventType` and `CompletionCandidate.State` against the current job under the rules below. Preserve `CompletionSubmission.Status` independently of `CompletionObservation.Status`.

1. Filter by owner, tenant, kind and event. Historical `COMPLETED`, `CANCELED` and `ERROR_THROWN` jobs have no pending handler to submit. A historical noncompletion cannot resolve a previously targeted job. Never count unrelated jobs or historical rows as attempts.
2. Apply the existing completion eligibility rules for `CREATED`, `FAILED`, `TIMED_OUT`, `TIMEOUT_UPDATED`, `RETRIES_UPDATED` and `MIGRATED`. Unknown states block. Recheck the same key and its current owner, tenant, kind, event and eligibility immediately before mutation. Fail on inconsistent identity. Never substitute a different job.
3. Merge every execution outcome, including on error. Keep immutable submission evidence separate from observation. A concurrent completion at recheck produces `not_submitted` plus `completed`. A rejected or uncertain submission followed by verified completion retains both facts. Unsatisfied outcomes and unstarted work block deletion.
4. An accepted submission may still be visible as pending. Reobserve within the original deadline, without resubmission. Use a matching completed observation or bounded same-key reconciliation to resolve the target. Missing or unreadable evidence alone cannot prove completion. A later observation may add proof but cannot erase an original submission or credit the handler to this purge.
5. A pending observation on the post-terminal search prevents release. Handle any new eligible work and recheck all conditions. A stale hit for an already handled key never triggers a second submission. A previous zero count cannot serve as the final check.

## 3. Execution transitions

| Step | Advance when | Otherwise |
| --- | --- | --- |
| Validate and plan | Complete scope, supported capability and valid controls | Reject invalid requests or fail incomplete planning. Return successful empty selection without prompting. |
| Preview or confirm | Valid nonempty mutation scope approved interactively or by established unattended controls | Preview and refusal submit nothing. No affected families means no listener loop. |
| Submit root cancellations | All root operations accepted or already satisfied | Retain partial facts and stop before deletion. |
| Observe family, then discover jobs | Fresh state reads followed by an exhaustive search | Unproven discovery fails. Complete eligible listeners even while instances remain active. |
| Recheck | All approved members stopped and that subsequent search proves no pending jobs, with no unresolved outcomes | Repeat on unfinished work within the same deadline. A definitive error or expiry blocks deletion. |
| Verify definitions | Every selected definition has zero unfinished work | Positive count returns to observation. A read failure stops cleanup. |
| Delete history | Exact approved members processed child first, skipping confirmed absence | Preserve partial history evidence. No definition request follows failed history cleanup. |
| Delete definitions | Original selection only, usual batch and removal checks unless explicitly waived | Preserve the existing failure or partial-failure outcome and prior listener facts. |

Recheck context before each side effect and at the transition into deletion. No cancellation-phase timeout carries over into the ordinary deletion waits. The caller's own cancellation or earlier deadline always applies.

## 4. Audit relationships

`PurgeListenerReport` contains the phase status, unique family counts, completed search count, submission and observation totals, ordered `PurgeListenerOutcome` items and an optional bounded blocker. Count an attempt once for a submission of `accepted`, `rejected` or `uncertain`. Count an observed completion independently. These counts can overlap. No per-poll rows, raw job payloads, job variables or transport diagnostics belong in the new evidence.

The [interface contract](contracts/purge.md) defines field names, omission, preview behavior, statuses and the Markdown equivalent. Derive each aggregate from the same ordered evidence used for the report. Record whether history deletion started separately from the existing definition-level `submitted` and `confirmed` flags.

### Audit fields

The following Go fields map to the [wire names and status values](contracts/purge.md#json-and-audit-reports).

| Fields | Meaning |
| --- | --- |
| `PurgeListenerReport.Status`, `PurgeListenerReport.Blocker` | Listener phase outcome and optional bounded reason. A later deletion failure preserves a confirmed phase. |
| `PurgeListenerReport.RootCount`, `PurgeListenerReport.InstanceCount`, `PurgeListenerReport.Rounds` | Distinct roots, all distinct members including roots and fully exhausted searches. |
| `PurgeListenerReport.AttemptedCount`, `PurgeListenerReport.AcceptedCount`, `PurgeListenerReport.ObservedCompletedCount` | Actual submissions, accepted submissions and observed completions, counted independently as above. |
| `PurgeListenerReport.Items`, `PurgeListenerOutcome.JobKey`, `PurgeListenerOutcome.ProcessInstanceKey` | One row per handled target in first-selection order, keyed by job with its original owner. Omit empty items. |
| `PurgeListenerOutcome.Submission`, `PurgeListenerOutcome.Observation`, `PurgeListenerOutcome.Reason` | Separate submission and observation values plus an optional stable reason for unsatisfied or unstarted work. |
| `AllProcessDefinitionsPurgeDeletionResult.HistoryStarted`, `AllProcessDefinitionsPurgeDeletionResult.HistoryStatus` | Actual history dispatch, even if a response fails, and history outcome. Omit a false start flag. |
| `AllProcessDefinitionsPurgeDeletionResult.SubmittedProcessDefinitionKeys`, `AllProcessDefinitionsPurgeDeletionResult.Items`, `AllProcessDefinitionsPurgeDeletionResult.Submitted`, `AllProcessDefinitionsPurgeDeletionResult.Confirmed`, `AllProcessDefinitionsPurgeDeletionResult.Status`, `AllProcessDefinitionsPurgeDeletionResult.NoWait` | Preserve [definition deletion evidence](contracts/purge.md#failure-and-completion) from started operations and the explicit confirmation choice. Exclude unstarted slots. |
