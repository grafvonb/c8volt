---
name: release-docs-review
description: Review and update c8volt release documentation with evidence-backed proposals and a separate decision for each affected document. Use only when explicitly requested for a release documentation pass; live example validation is a separate workflow.
---

# Release documentation review

Use this manually invoked skill for a recurring release documentation pass. Keep the review focused on what operators need to understand and do. Do not treat prompt templates under `specs/prompts/` as evidence of product behavior.

## Intake

Ask for missing release information in one concise message. Prefill facts already established in the conversation or repository and let the user correct them:

- Intended version and whether it is upcoming or released. Ask for a release date only if one is known; never invent one or describe an upcoming release as shipped.
- Previous release tag and target commit or branch for the comparison. Resolve an unspecified target to the current checkout and state that assumption.
- Any focus areas, excluded documents, or requested mode: findings only or proposed updates.

Continue read-only investigation while waiting for answers that do not affect it. If the baseline or target is uncertain, do not attribute changes to the release until the range is resolved. Respect any user restriction on edits, commands, tests, or external access.

## Review

Compare the chosen refs and build a short inventory of user-facing changes. Use changed implementation and command metadata as evidence of shipped behavior; use feature artifacts under `specs/<number>-<feature>/` for intent and tests for supported claims. Exclude `specs/prompts/**` from the change inventory. Distinguish current behavior, planned behavior, and unverified runtime behavior.

Review relevant source documents: root `README.md`; `docs/ops/` including the index and every playbook; `docs/configuration.md`; `docs/camunda-cli.md`; `docs/ai-search-context.md`; `docs/llms.txt`; `docs/use-cases.md`; and any other public page affected by the range. Check changed command help and its generated `docs/cli/` page. Read external linked or published material when the user requests it or when a claim depends on it; report inaccessible or older public material rather than assuming it matches the checkout.

For changed operations, verify command names and examples, flags, version limits, selection scope, preview and approval, mutations, wait and confirmation behavior, empty results, partial failures, output modes, and reports. Scan unchanged ops guides for stale cross-references and contradictions without turning every release into a full code audit. Keep operational safety detail in the relevant guide. Make the README and public entry pages concise; fix grammar, ambiguous wording, repetition, and overly technical explanations without removing facts needed for an operator's decision.

Check the operator narrative in each affected command's source help and guide. Establish the ordinary path from implementation evidence: selection, preview if supported, required approval, execution, and default confirmation. Present that path before optional modes. Keep a conditional safety requirement such as `--force` beside the condition that requires it; place unattended approval (`--auto-confirm` or supported `--automation`), specialized mutations, reduced waiting such as `--no-wait`, and unusual retry or failure paths afterward, near the step they affect. Verify each flag's actual effect instead of treating these modes as interchangeable or assuming that reduced waiting bypasses safety checks. Use separate headings when they improve scanning, not for every flag.

Lead examples with an ordinary preview and confirmed execution where applicable. Put specialized examples in the relevant guide section and check that their selectors match the resource or fixture used to demonstrate the behavior. Keep the command synopsis concise, detailed safeguards in the operator guide, and release highlights in the README or public entry pages. Prioritize changed behavior; propose changes to unchanged documents only for a factual contradiction or a materially confusing ordinary path, not for stylistic uniformity.

## Propose and decide per document

Show a brief inventory of documents reviewed, including those needing no change. For **each document proposed for change**, present separately:

1. The current issue and supporting source locations.
2. The exact proposed wording or a focused diff, including any affected examples or links.
3. The expected effect on generated or published pages.

Ask the user to choose **approve as written**, **provide their own wording or approach**, **request a revision**, or **skip** for that document. Accept free-text proposals and revise until the user approves or skips. Do not infer approval from silence, a decision on another document, or general approval to review the release. Do not edit a document before its proposal is approved. Apply a user-approved custom proposal after checking it against source behavior; surface any factual conflict before editing.

When a README or command metadata change would regenerate `docs/index.md` or a CLI page, identify each affected generated document and ask for a decision on it too. Obtain approval for the source changes and the generation step before writing generated files. If exact generated wording cannot be previewed without a run, say so and defer its approval until it can be previewed. Follow `AGENTS.md`: update command metadata, do not hand-edit `docs/cli/`, and use `make docs-content` only when the user permits that run. If generation is not permitted, leave generated pages untouched and report them as pending.

## Apply and report

Apply only approved proposals. Keep release highlights short and label an upcoming release accurately. Preserve stable docs and existing voice unless a change is needed for accuracy or clarity. Do not commit, publish, run a live Camunda example audit, or perform cluster operations as part of this skill. Run tests or documentation generation only when allowed by the user and applicable repository instructions; report checks actually performed.

End with the changed documents, skipped or unresolved proposals, generated pages still pending, and any claims that static review could not verify. A separately requested live audit may use `specs/prompts/release-docs-help-example-validation.md`; this skill does not invoke it automatically.
