# Repository skills

This directory holds reusable, c8volt-specific workflows under Git. Each skill lives in its own directory with a `SKILL.md` entry point. Add supporting files inside that skill's directory only when they help its workflow.

These skills are intentionally outside the agent runtime skill directories (`.agents/skills/` and `.codex/skills/`). They are available by explicit file path and do not enter ordinary agent context automatically.

## Available skills

| Skill | Purpose | How to use |
| --- | --- | --- |
| [Release documentation review](release-docs-review/SKILL.md) | Compare a release with its baseline, review technical and public documentation, and seek a decision on each proposed document update. | Ask: `Read and use skills/release-docs-review/SKILL.md to review the upcoming v5.1.0 documentation against v5.0.3. Propose changes only; do not edit or run validation.` |

The requested skill governs only that task. It does not authorize edits, validation runs, commits, publication, or live cluster access beyond what the request permits.

## Adding a skill

Create `skills/<skill-name>/SKILL.md` with a clear name, a short description of when to use it, and the workflow's decisions and boundaries. Add one row to the catalog above. Keep release-specific facts in the request or release artifacts so the skill remains reusable. Do not copy a skill into an automatic discovery directory merely to make it available; reference its path when needed.
