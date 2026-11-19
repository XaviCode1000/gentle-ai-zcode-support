---
name: code-mode
description: "Trigger: chaining many tool, API, CLI, or MCP calls in one flow. One script runs the whole chain and returns only final results, not intermediate payloads."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Load this skill when a task needs more than a handful of sequential, dependent
tool/API/CLI/MCP calls, when the same interaction repeats, or when intermediate
results would flood the conversation without adding decision value. Do not load
it for one or two independent calls: direct tool invocation is cheaper there.

## Hard Rules

- One script, one outcome: the script performs the entire chain and returns
  only the final result (plus a compact failure report when it fails). Never
  stream intermediate tool outputs into the conversation.
- Never fabricate results. If the chain fails partway, report the exact step,
  the error, and what completed. A failed chain is a failed chain, not a
  partial success.
- Read-only by default. A chain that mutates state (writes, sends, purchases,
  deletions) runs only under the same authorization each individual call would
  need; chaining must not lower the consent bar. Mutating chains stay
  reversible or checkpointed when the platform allows it.
- No secrets in scripts, arguments, logs, or error output. Read credentials
  from the environment or the platform's credential store inside the script.
- Bound the execution: timeout, page/loop limits, and a byte cap on captured
  output. A runaway chain is worse than a slow conversation.
- Use the platform's real execution surface (shell, run tool, sandbox). If the
  runtime offers a sandboxed code-execution or code-mode surface, prefer it
  over ad-hoc shell scripts.

## Decision Gates

| Situation | Action |
| --- | --- |
| 1-2 independent calls | Invoke tools directly; this skill does not pay off. |
| ≥3 dependent calls (output feeds next input) | One script; chain locally. |
| Same multi-step flow repeats across turns | One script, saved and parameterized. |
| Many optional operations from one server/API | Discovery-first patterns below. |
| Chain mutates external state | Same consent as the individual calls; checkpoint or refuse. |
| Platform has native code mode / sandboxed tool execution | Use it before hand-rolling a script. |

## Execution Steps

1. Pick the smallest surface that reaches every step of the chain:
   existing CLIs > platform APIs > MCP tools > raw protocol. CLIs and
   platform APIs beat MCP round-trips when both exist.
2. Write the script against that surface. For MCP stdio servers, speak
   JSON-RPC over the server's stdio: initialize, call the needed tools,
   parse results — a ~30-line helper per transport, reusable across tasks.
   For HTTP/SSE servers, call the endpoint directly with the session header.
3. Return the final result only. Include a one-line-per-step status trail so
   a failure points at the exact step.
4. Report honestly: what ran, what failed, what was skipped. Never let a
   wrapper script turn a partial failure into a clean-looking result.

## Designing code-mode servers (secondary)

When asked to BUILD a server whose clients will use code mode, collapse the
API into two meta-tools instead of exposing every operation:

- `search(code)` — the client runs a snippet against an in-memory spec/index
  to discover relevant operations on demand (three-stage default:
  search → get_schema(names) → execute; single-stage only for small static
  surfaces; add tag stage for large categorized APIs).
- `execute(code)` — a sandboxed program that chains server-side calls and
  returns final results. Inject credentials server-side; never expose them in
  tool parameters or descriptions. Sandboxing limits (duration, memory, no
  filesystem, no unapproved network) are not optional.

Recommend building this shape when a surface exceeds roughly 20-30
operations, its tool definitions cost more than ~10K tokens, or chains are
common. Skip it below ~10 operations: direct tools are simpler and cheaper.

## Output Contract

The script's final report states: steps executed, final result, any partial
failure with its exact step and error, and output size. The conversation
carries that report, not the intermediate payloads.
