#!/bin/sh
# gentle-ai ZCode review-relay Stop-hook host. The gentle-ai binary renders
# this script at reconcile time, baking the owning binary path (@@GENTLE_AI_BINARY@@),
# the isolated state home (@@GENTLE_AI_HOME@@), and the relay contract
# (@@GENTLE_AI_CONTRACT@@) in verbatim; drift between what is baked here and
# the running writer is what a reconcile repairs.
#
# This is the host half of the pi-style materialize/submit relay for the
# zcode_host_relay transport: on every Stop event it asks the gentle-ai
# ledger what the review needs next, hands the Go-materialized opaque reviewer
# prompt to the session verbatim, and submits the model's raw result back
# through the exact --input binding Go admits. Go owns prompt materialization,
# admission, budgets, receipts, and gates; this script only relays bytes and
# never authors review content.
#
# Failure policy: every failure path exits 0 with no output, so a broken relay
# never blocks a ZCode session and never fabricates a capture. jq is the one
# external tool this script needs for strict JSON handling; without it the
# relay stays dormant rather than guessing at bytes.

set -u

binary="@@GENTLE_AI_BINARY@@"
home="@@GENTLE_AI_HOME@@"
contract="@@GENTLE_AI_CONTRACT@@"

command -v jq >/dev/null 2>&1 || exit 0
[ -n "$binary" ] && [ -x "$binary" ] || exit 0
[ -n "$home" ] || exit 0

# The compiled review boundary admits this host only while it declares the
# exact relay contract, and every ledger invocation below must resolve this
# binary's isolated state home.
export GENTLE_AI_ZCODE_RELAY_CONTRACT="$contract"
export GENTLE_AI_HOME="$home"

payload="$(cat)" || exit 0
[ -n "$payload" ] || exit 0

cwd="$(printf '%s' "$payload" | jq -r '.cwd // empty' 2>/dev/null)"
[ -n "$cwd" ] && [ -d "$cwd" ] || cwd="$PWD"
[ -n "$cwd" ] && [ -d "$cwd" ] || exit 0

session="$(printf '%s' "$payload" | jq -j '.session_id // .sessionId // empty' 2>/dev/null | tr -c 'A-Za-z0-9._-' '_' | cut -c 1-64)"
case "$session" in
	"" | "." | "..") session="default" ;;
esac

state="$home/zcode-relay/$session"
pending="$state/pending.json"
staged="$state/staged-result.json"

# The client allows at most three Stop continuations per stop-chain. Between
# two rounds of progress (a staged result actually consumed) the script issues
# at most this many continuations, so a model that never stages a result can
# never loop the session; the operator owns the round after that.
max_issues=3

cd "$cwd" || exit 0

# descriptor_checks validates one relay descriptor (pending.json shape) for
# exactly one --input={{value}} slot and nothing but --flag=value tokens, and
# leaves the submission descriptor's argv on stdout as tokens, one per line.
# It prints nothing and fails when the descriptor cannot be trusted.
descriptor_tokens() {
	printf '%s' "$1" | jq -r '.submission.argument_tokens[]' 2>/dev/null
}

descriptor_placeholder_count() {
	printf '%s' "$1" | jq '[.submission.argument_tokens[] | select(. == "--input={{value}}")] | length' 2>/dev/null
}

descriptor_operation() {
	printf '%s' "$1" | jq -r '.submission.operation_token // empty' 2>/dev/null
}

# clear_pending drops the recorded binding and staged bytes. Refused or
# malformed bytes are never retried: STATUS reoffers whatever is still
# pending, and a stale binding is reissued fresh by the next discovery.
clear_pending() {
	rm -f "$pending" "$staged"
}

# issue_continuation drives one pending round from $descriptor: it
# re-materializes the Go-issued prompt, then emits the Stop continuation that
# hands the prompt verbatim to the session with the staged-result instruction.
issue_continuation() {
	descriptor="$1"
	issues="$2"

	operation="$(descriptor_operation "$descriptor")"
	[ -n "$operation" ] || return 1
	[ "$(descriptor_placeholder_count "$descriptor")" = "1" ] || return 1

	# Build the materialize argv: the submission descriptor repeats every
	# binding token including --agent, so its only difference from the
	# materialize prelude is the --input slot itself. Any non-flag token is a
	# descriptor this script refuses to guess at.
	set --
	while IFS= read -r token; do
		[ -n "$token" ] || continue
		case "$token" in
			--input={{value}}) set -- "$@" "--materialize=true" ;;
			--*) set -- "$@" "$token" ;;
			*) return 1 ;;
		esac
	done <<DESCRIPTOR_TOKENS
$(descriptor_tokens "$descriptor")
DESCRIPTOR_TOKENS

	prompt="$("$binary" review "$operation" "$@" 2>/dev/null)" || {
		clear_pending
		return 1
	}
	[ -n "$prompt" ] || {
		clear_pending
		return 1
	}

	instruction="The gentle-ai review ledger requested this reviewer round. Below is the exact Go-materialized reviewer task.

Execute the task exactly as written, write your complete strict JSON result to exactly this path, and then stop:
$staged

Do not summarize the task, do not modify the gentle-ai review ledger or its state files, and write nothing except the result file.

--- BEGIN REVIEWER TASK (verbatim, Go-materialized) ---
$prompt
--- END REVIEWER TASK ---"

	jq -n --arg reason "$instruction" '{decision: "block", reason: $reason, hookSpecificOutput: {hookEventName: "Stop", additionalContext: $reason}}'
}

# consume_pending drives the recorded binding. A staged result is submitted
# through the exact recorded tokens: success clears the state and lets
# discovery offer the next round; a refusal counts as one unproductive
# continuation (bounded like every other unproductive Stop) and stays silent
# so refused bytes are never retried in the same breath. Missing bytes keep
# the binding for a bounded re-issue.
consume_pending() {
	if [ ! -f "$pending" ]; then
		return 0
	fi
	issues="$(jq -r '.issues // 0' "$pending" 2>/dev/null)"
	case "$issues" in
		'' | *[!0-9]*) issues=0 ;;
	esac

	if [ ! -f "$staged" ]; then
		if [ "$issues" -ge "$max_issues" ]; then
			# Unproductive continuations are exhausted for this binding: stop
			# issuing and leave the operator in charge. The binding stays
			# recorded so a manual submission can still complete the round.
			exit 0
		fi
		descriptor="$(cat "$pending")" || exit 0
		issues=$((issues + 1))
		printf '%s' "$descriptor" | jq -c --argjson n "$issues" '.issues = $n' > "$pending.tmp" 2>/dev/null &&
			mv "$pending.tmp" "$pending" || exit 0
		if ! issue_continuation "$descriptor" "$issues"; then
			clear_pending
		fi
		exit 0
	fi

	descriptor="$(cat "$pending")" || exit 0
	operation="$(descriptor_operation "$descriptor")"
	[ "$(descriptor_placeholder_count "$descriptor")" = "1" ] || {
		clear_pending
		return 0
	}
	[ -n "$operation" ] || {
		clear_pending
		return 0
	}

	set --
	while IFS= read -r token; do
		[ -n "$token" ] || continue
		case "$token" in
			--input={{value}}) set -- "$@" "--input=$staged" ;;
			--*) set -- "$@" "$token" ;;
			*)
				clear_pending
				return 0
				;;
		esac
	done <<DESCRIPTOR_TOKENS
$(descriptor_tokens "$descriptor")
DESCRIPTOR_TOKENS

	if "$binary" review "$operation" "$@" >/dev/null 2>&1; then
		# Progress: the round is complete and discovery may offer the next one.
		clear_pending
		return 0
	fi
	# The submission was refused. Count it against the same unproductive cap,
	# drop the refused bytes, keep the binding for a bounded re-issue, and
	# stay silent: refused bytes are never retried in the same breath, and
	# STATUS reoffers what is still pending when the operator asks.
	rm -f "$staged"
	issues=$((issues + 1))
	if [ "$issues" -ge "$max_issues" ]; then
		clear_pending
		exit 0
	fi
	printf '%s' "$descriptor" | jq -c --argjson n "$issues" '.issues = $n' > "$pending.tmp" 2>/dev/null &&
		mv "$pending.tmp" "$pending"
	exit 0
}

if [ -f "$pending" ]; then
	consume_pending
fi

# Discover the next round straight from the ledger: the negotiated transition
# owns lens sequencing, so this script never tracks review state of its own.
status_json="$("$binary" review status --contract=gentle-ai.review-integration/v2 --agent=zcode --next-transition=true 2>/dev/null)" || exit 0
kind="$(printf '%s' "$status_json" | jq -r '.next_transition.kind // empty' 2>/dev/null)"
[ "$kind" = "collect" ] || exit 0

descriptor="$(printf '%s' "$status_json" | jq -c '
	[.next_transition.collect.inputs[]?
		| select((.capture_operation | startswith("review.")) and (.submission.value.domain == "artifact_path_or_stdin"))]
	| if length > 0 then .[0] | {submission: {operation_token: .submission.operation_token, argument_tokens: .submission.argument_tokens}} else empty end
' 2>/dev/null)" || exit 0
[ -n "$descriptor" ] || exit 0

mkdir -p "$state" || exit 0

# Record the binding before the prompt is materialized, so a mid-flight
# failure leaves the state a following Stop can resume from.
printf '%s' "$descriptor" | jq -c '. + {issues: 1}' > "$pending" 2>/dev/null || {
	rm -f "$pending"
	exit 0
}

if ! issue_continuation "$descriptor" 1; then
	clear_pending
fi
exit 0
