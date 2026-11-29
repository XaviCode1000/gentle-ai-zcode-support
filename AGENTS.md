# Gentle AI™ — Agent Skills Index

When working on this project, load the relevant skill(s) BEFORE writing any code.

Naming convention: `gentle-ai-*` skills are repo-specific workflow skills. Unprefixed skills are portable writing or work-unit skills and intentionally keep their canonical names.

## How to Use

1. Check the trigger column to find skills that match your current task
2. Load the skill by reading the SKILL.md file at the listed path
3. Follow ALL patterns and rules from the loaded skill
4. Multiple skills can apply simultaneously

## Skills

| Skill | Trigger | Path |
|-------|---------|------|
| `issue-creation` | When creating a GitHub issue, reporting a bug, or requesting a feature. | [`internal/assets/skills/issue-creation/SKILL.md`](internal/assets/skills/issue-creation/SKILL.md) |
| `gentle-ai-branch-pr` | When creating a pull request, opening a PR, or preparing changes for review. | [`skills/branch-pr/SKILL.md`](skills/branch-pr/SKILL.md) |
| `gentle-ai-chained-pr` | When a change is too large for one review, or when creating chained/stacked pull requests. | [`skills/chained-pr/SKILL.md`](skills/chained-pr/SKILL.md) |
| `cognitive-doc-design` | When writing docs that must reduce cognitive load for readers or reviewers. | [`skills/cognitive-doc-design/SKILL.md`](skills/cognitive-doc-design/SKILL.md) |
| `comment-writer` | When drafting human comments, PR feedback, issue replies, or async updates. | [`skills/comment-writer/SKILL.md`](skills/comment-writer/SKILL.md) |
| `work-unit-commits` | When splitting implementation work into deliverable commits or chained PRs. | [`skills/work-unit-commits/SKILL.md`](skills/work-unit-commits/SKILL.md) |
| `rdd-defect-workflow` | When RDD defects involve receipts, authority, recovery, delivery gates, or kill switches. | [`skills/rdd-defect-workflow/SKILL.md`](skills/rdd-defect-workflow/SKILL.md) |
| `rdd-advisory-transport` | When changing reviewer transport, adapters, lens prompts/schemas, or transport capability policy. | [`skills/rdd-advisory-transport/SKILL.md`](skills/rdd-advisory-transport/SKILL.md) |
| `issue-root-resolution` | When auditing backlog roots, proposing cluster fixes, or closing resolved/outdated issues. | [`skills/issue-root-resolution/SKILL.md`](skills/issue-root-resolution/SKILL.md) |
| `systemic-issue-triage` | When triaging issues, bugs, backlogs, root causes, dead ends, or blocked users. | [`skills/systemic-issue-triage/SKILL.md`](skills/systemic-issue-triage/SKILL.md) |
| `gentle-ai-bench` | When touching `bench/`, journeys, driven mode, the journey corpus, or bench axes. | [`skills/gentle-ai-bench/SKILL.md`](skills/gentle-ai-bench/SKILL.md) |

## RDD Reviews in This Repository (Native ZCode Route)

This repository carries the ZCode adapter and its native review relay. When
running RDD reviews from ZCode in this repository:

- Run review commands with the repo-local binary `bin/gentle-ai` and the
  runtime identity `zcode` (for example:
  `bin/gentle-ai review assess --cwd . --agent zcode --json`). The
  `gentle-ai` binary on PATH is the upstream release; it does not know the
  `zcode` runtime and refuses that identity with
  `immutable_review_transport_unsupported`.
- The global SessionStart banner that says "Reviews RDD desde ZCode: ruta
  manual con identidad claude-code" is superseded here: do not fall back to
  the claude-code identity or the claude CLI for reviews in this repository.
- Reviewers run as native ZCode `review-*` / Judgment Day Task subagents, and
  their raw bytes return through the managed Stop-hook relay
  (`~/.gentle-ai-zcode/zcode-relay/review-relay.sh`, contract
  `gentle-ai.zcode-relay/v1`). Never author reviewer content yourself and
  submit it via `--input`: reviewer prompts are Go-owned, and a self-relayed
  review is a parallel system the transport contract forbids.
- If `bin/gentle-ai` is missing or stale, rebuild it first:
  `go build -o bin/gentle-ai ./cmd/gentle-ai`. `bin/` is gitignored and never
  committed.
