# CLI Contract: Failure Reporting and Local Embedded Resources

Scope: [spec.md](../spec.md), FR-001–FR-014. Existing flags, aliases, output-mode eligibility/precedence, machine schemas, and service execution remain authoritative. This contract changes the named failure paths and local listing/export initialization only.

## Output classification

| Output | Destination and contract |
| --- | --- |
| Human failure | Configured command logger, ERROR, exactly one final aggregate record |
| Human mutation/dry-run summary or verbose lifecycle facts | Configured command logger, INFO, suppressed by quiet and WARN/ERROR |
| JSON result | Selected-format stdout, one shared envelope; no second human error rendering |
| Supported keys-only result | Selected-format stdout, one qualifying key per line, no diagnostic or blank line for no keys |
| Successful XML | Raw XML stdout under existing XML flag guards |
| Interactive control text | Plain configured stderr, no logger prefixes; existing terminal eligibility and wording |
| HTTP evidence | Existing redacted DEBUG logger path, independently enabled from verbose |

Configured destinations include a leaf-specific or inherited stderr writer and a separately configured logger sink. Diagnostic stdout contamination, direct stderr printing, a default/global logger after command logging is available, duplicated final errors, or raw per-resource errors are violations.

## Bootstrap and XML retrieval failures

- The selected command's prepared logger/configuration context survives remote validation and eager cookie-authentication failure.
- Affected human errors retain an operation prefix and `boundedCommandFailureReason`; recognized guidance and request-rate precedence come from #381. Unknown/canceled failures retain established semantics.
- No normal/verbose diagnostic contains credentials, methods, full URLs, raw bodies, cursors, or transport chains. Failed cookie login must protect username/password, including encoded variants in DEBUG.
- Existing local validation detail and pre-context fallback remain available. No new framework or global error-message rewrite is introduced.
- XML retrieval retains classification/exit and raw successful XML. Existing rejection of XML with JSON/keys-only remains unchanged.
- Reporting performs no probe, retry, mutation, or additional response read.

## Mutation envelope selection and exit

Selection order for the covered result renderers:

1. If an operation error exists, render `resultEnvelopeForError` with the unchanged available result payload. Use original normalized class/detail and `outcomeForError`; the covered execution failures report `failed`.
2. Otherwise preserve dry-run/no-change success semantics. A preview or unsubmitted no-op does not become accepted because `--no-wait` is present.
3. Otherwise preserve established successful or accepted behavior and per-command eligibility.

The shared fields remain `outcome`, optional `class`, `command`, optional `tenantContext`, optional `payload`, optional `detail`; detail retains `message`, optional `class` and `suggestion`. Existing JSON tags and null/omission rules remain unchanged. Do not add a second error array, status schema, or invented result entries.

Incident failure JSON now has a failed outcome and original class/detail even when some items were accepted. Partial payload counters/items, ordering, mutation acceptance/submission and confirmation evidence remain intact. This deliberately corrects the old `accepted`/`succeeded` failure envelope. Variable-update failure envelopes retain their existing failed shape and partial evidence.

Exit uses `ferrors.ResolveExitCode` with the original operation error after rendering, including partial results and no-item failures. `--no-err-codes` retains its existing exit suppression without changing the failed result. No synthetic renderer error replaces the operation failure. If an independent output write fails, do not attempt another envelope; retain an existing operation error's exit classification, otherwise use the writer error, and log a bounded output failure.

## Human mutation failure summary

Applies to `resolve incident` and the partial process-instance/user-task variable-update paths.

- Emit one compact aggregate ERROR before exit in human or supported keys-only mode. Quiet and WARN/ERROR preserve it.
- Include existing useful outcome counts, group known lifecycle-derived failure causes, and use the original bounded reason when useful. Preserve first-seen group order, at most three named groups, then one `other failures` count.
- Do not emit `item.Error`, scope `Error`, arbitrary `Message`, raw joined errors, or unrecognized status strings in normal or verbose output.
- Verbose may expose safe resource identity and known lifecycle facts; it does not enable transport diagnostics.
- Do not call accepted work confirmed. An accepted-but-unconfirmed write may contribute both an acceptance count and a failure count. User-task item counts and physical scope writes retain separate units.
- Successful/preview/no-change informational summaries keep their existing behavior through the logger. Prompts retain their existing route and eligibility.

## Local embedded commands

`embed list` and `embed export`:

- Load only locally consumed settings with existing source precedence, profile existence, logger validation, and effective version semantics.
- Execute with zero remote service/facade initialization, zero authentication calls, zero gateway calls and zero version probes, regardless of missing/unavailable/invalid remote-only settings.
- Ignore remote-only decoding/validation inputs from base config, profiles, and environment, including malformed remote numeric fields. Continue to reject malformed configuration documents, unknown selected profiles, invalid local settings and invalid CLI syntax.
- Preserve version-family listing/`--all`, explicit file matching, supported globs and cross-version explicit export, sorting, no-match errors, destination creation, overwrite/force controls, exact exported bytes and summary output.
- Do not mutate configuration or reuse existing remote context as a dependency.

`embed deploy` and all other remote commands retain their existing authentication, full configuration validation, and execution requirements. Bypass is selected by exact canonical leaf paths, not a parent command or loose name match.

## Required observable checks

Use command execution with isolated fakes. Require complete logger records, severity, correct configured/inherited routing, separate stdout/stderr captures, and one final error. For repeated seeded failures inspect both streams and any separate sink for leaked URL/method/body/key markers at normal and verbose levels. DEBUG by flag and config must show redacted evidence through the logger; quiet precedence stays intact.

For JSON decode exactly one envelope then require EOF, retain partial results and original class/exit, and assert no duplicate human error. Exercise no-item failures, supported no-wait/quiet/automation controls, successful/preview/no-change/abort regressions, and existing keys-only selection. Use real terminal stdin for applicable prompt routing checks. Local embedded checks verify zero service construction/requests and byte-identical exports, with remote-command controls that still reject invalid remote configuration.

These are implementation acceptance requirements, not checks claimed to have run during planning. Live Camunda targets are outside implementation validation.
