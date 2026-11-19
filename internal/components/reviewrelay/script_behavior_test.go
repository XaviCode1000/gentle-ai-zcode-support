package reviewrelay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// lensSubmissionFixture is the exact machine-readable shape the negotiated
// collect transition renders for one host-relay lens round (pinned by
// internal/cli/review_next_transition_test.go): a submission descriptor
// repeating every binding token including --agent, ending in the
// --input={{value}} slot.
func lensSubmissionFixture(operation string, agent string) map[string]any {
	return map[string]any{
		"kind":        "collect",
		"reason_code": "reviewer_results_required",
		"collect": map[string]any{
			"inputs": []any{map[string]any{
				"name":              "reviewer_result",
				"capture_operation": "review." + operation,
				"submission": map[string]any{
					"operation_token": operation,
					"argument_tokens": []any{
						"--lineage=review-relay", "--expected-revision=sha256:" + strings.Repeat("a", 64),
						"--target=sha256:" + strings.Repeat("b", 64),
						"--repository-context=rctx2_" + strings.Repeat("c", 64),
						"--lens=review-reliability", "--order=0",
						"--subject-hash=sha256:" + strings.Repeat("d", 64),
						"--agent=" + agent,
						"--input={{value}}",
					},
					"value": map[string]any{"slot": "reviewer_result", "domain": "artifact_path_or_stdin", "substitution_location": 8},
				},
			}},
		},
	}
}

func statusFixture(t *testing.T, dir string, transition map[string]any) string {
	t.Helper()
	path := filepath.Join(dir, "status.json")
	raw, err := json.Marshal(map[string]any{"schema": "gentle-ai.review-target-status/v1", "next_transition": transition})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeFakeGentleAI writes the fake owning binary the relay script drives. It
// records every invocation (cwd, relay handshake, baked home, argv) and
// answers the three ledger verbs from fixtures the test controls through
// FAKE_* environment variables, which the relay passes through untouched.
func writeFakeGentleAI(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "fake-gentle-ai")
	script := "#!/bin/sh\n" +
		`printf '%s|CONTRACT=%s|HOME=%s|%s\n' "$(pwd)" "$GENTLE_AI_ZCODE_RELAY_CONTRACT" "$GENTLE_AI_HOME" "$*" >> "$FAKE_LOG"` + "\n" +
		"for argument in \"$@\"; do\n" +
		"  case \"$argument\" in\n" +
		"    --next-transition=true) cat \"$FAKE_STATUS_JSON\"; exit 0 ;;\n" +
		"    --materialize=true)\n" +
		"      if [ -n \"$FAKE_MATERIALIZE_FAIL\" ]; then exit 1; fi\n" +
		"      cat \"$FAKE_PROMPT_FILE\"; exit 0 ;;\n" +
		"    --input=*)\n" +
		"      if [ -n \"$FAKE_CAPTURE_FAIL\" ]; then exit 1; fi\n" +
		"      echo '{\"captured\": true}'; exit 0 ;;\n" +
		"  esac\n" +
		"done\n" +
		"exit 0\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// runRelayScript runs the rendered relay script with the given stdin payload
// and process working directory. It returns stdout, stderr, and the exit
// error (nil for exit 0). extraEnv carries the fake-binary controls
// (FAKE_LOG, FAKE_STATUS_JSON, ...) which the relay passes through.
func runRelayScript(t *testing.T, scriptPath, payload, workingDir string, extraEnv map[string]string) (string, string, error) {
	t.Helper()
	cmd := exec.Command(scriptPath)
	cmd.Dir = workingDir
	cmd.Stdin = strings.NewReader(payload)
	cmd.Env = os.Environ()
	for key, value := range extraEnv {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// assertStopContinuation parses stdout strictly and asserts the exact
// Stop-hook continuation envelope: the recognized keys only, a block decision
// whose reason carries the prompt verbatim plus the staged-result instruction,
// and the Stop-named additionalContext twin.
func assertStopContinuation(t *testing.T, stdout, prompt, stagedPath string) {
	t.Helper()
	var document map[string]json.RawMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &document); err != nil {
		t.Fatalf("continuation output is not JSON: %v\n%s", err, stdout)
	}
	wantKeys := []string{"decision", "hookSpecificOutput", "reason"}
	gotKeys := make([]string, 0, len(document))
	for key := range document {
		gotKeys = append(gotKeys, key)
	}
	if !reflect.DeepEqual(sortedStrings(gotKeys), wantKeys) {
		t.Fatalf("continuation keys = %v, want exactly %v (the hook output schema is strict)", gotKeys, wantKeys)
	}
	var decision string
	if err := json.Unmarshal(document["decision"], &decision); err != nil || decision != "block" {
		t.Fatalf("decision = %q (%v), want \"block\"", decision, err)
	}
	var reason string
	if err := json.Unmarshal(document["reason"], &reason); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, prompt) {
		t.Fatalf("continuation reason does not carry the Go-materialized prompt verbatim:\n%s", reason)
	}
	if !strings.Contains(reason, stagedPath) {
		t.Fatalf("continuation reason does not name the staged result path %q:\n%s", stagedPath, reason)
	}
	var specific map[string]json.RawMessage
	if err := json.Unmarshal(document["hookSpecificOutput"], &specific); err != nil {
		t.Fatal(err)
	}
	var event, additional string
	if err := json.Unmarshal(specific["hookEventName"], &event); err != nil || event != "Stop" {
		t.Fatalf("hookEventName = %q (%v), want \"Stop\"", event, err)
	}
	if err := json.Unmarshal(specific["additionalContext"], &additional); err != nil || additional != reason {
		t.Fatalf("additionalContext = %q (%v), want the continuation reason verbatim", additional, err)
	}
}

func sortedStrings(values []string) []string {
	out := append([]string(nil), values...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// writeRelayScript renders and installs a relay script whose baked binary is
// the fake, returning the script path. userHome only needs a detected ZCode
// install for Reconcile's own guard, which this helper bypasses by writing
// the rendered bytes directly, exactly as Reconcile would.
func writeRelayScript(t *testing.T, fakeBinary, stateHome string) string {
	t.Helper()
	scriptPath := ZcodeReviewRelayScriptPath(stateHome)
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	rendered, err := RenderZcodeReviewRelayScript(fakeBinary, stateHome)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptPath, rendered, 0o755); err != nil {
		t.Fatal(err)
	}
	return scriptPath
}

func TestRelayScriptIssuesContinuationForPendingLens(t *testing.T) {
	fakeDir := t.TempDir()
	fakeBinary := writeFakeGentleAI(t, fakeDir)
	logPath := filepath.Join(fakeDir, "invocations.log")
	repo := t.TempDir()
	prompt := "You are the reliability lens reviewer. Frozen target sha256:" + strings.Repeat("b", 64) + ".\nRead tracked.go and emit strict JSON."
	if err := os.WriteFile(filepath.Join(fakeDir, "prompt.txt"), []byte(prompt), 0o600); err != nil {
		t.Fatal(err)
	}
	stateHome := t.TempDir()
	scriptPath := writeRelayScript(t, fakeBinary, stateHome)
	stagedPath := filepath.Join(stateHome, "zcode-relay", "sess-1", "staged-result.json")
	fakeEnv := map[string]string{
		"FAKE_LOG":         logPath,
		"FAKE_STATUS_JSON": statusFixture(t, fakeDir, lensSubmissionFixture("capture-result", "zcode")),
		"FAKE_PROMPT_FILE": filepath.Join(fakeDir, "prompt.txt"),
	}

	payload := fmt.Sprintf(`{"cwd": %q, "session_id": "sess-1"}`, repo)
	stdout, stderr, err := runRelayScript(t, scriptPath, payload, t.TempDir(), fakeEnv)
	if err != nil {
		t.Fatalf("relay script exit = %v, stderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("relay script wrote stderr: %s", stderr)
	}
	assertStopContinuation(t, stdout, prompt, stagedPath)

	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	invocations := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(invocations) != 2 {
		t.Fatalf("relay made %d binary invocations, want status then materialize:\n%s", len(invocations), log)
	}
	if !strings.Contains(invocations[0], "review status --contract=gentle-ai.review-integration/v2 --agent=zcode --next-transition=true") {
		t.Fatalf("status invocation = %q", invocations[0])
	}
	if !strings.Contains(invocations[0], "CONTRACT=gentle-ai.zcode-relay/v1") || !strings.Contains(invocations[0], "HOME="+stateHome) {
		t.Fatalf("status invocation lost the baked handshake or home: %q", invocations[0])
	}
	if !strings.HasPrefix(invocations[0], repo+"|") {
		t.Fatalf("status invocation did not run in the payload's repository: %q", invocations[0])
	}
	if !strings.Contains(invocations[1], "review capture-result") || !strings.Contains(invocations[1], "--materialize=true") || !strings.Contains(invocations[1], "--agent=zcode") {
		t.Fatalf("materialize invocation = %q", invocations[1])
	}
	if strings.Contains(invocations[1], "--input=") {
		t.Fatalf("materialize invocation leaked the submission slot: %q", invocations[1])
	}

	pendingRaw, err := os.ReadFile(filepath.Join(stateHome, "zcode-relay", "sess-1", "pending.json"))
	if err != nil {
		t.Fatalf("relay did not record the pending submission: %v", err)
	}
	var pending struct {
		Submission struct {
			OperationToken string   `json:"operation_token"`
			ArgumentTokens []string `json:"argument_tokens"`
		} `json:"submission"`
		Issues int `json:"issues"`
	}
	if err := json.Unmarshal(pendingRaw, &pending); err != nil {
		t.Fatal(err)
	}
	if pending.Submission.OperationToken != "capture-result" || len(pending.Submission.ArgumentTokens) != 9 || pending.Issues != 1 {
		t.Fatalf("pending state = %#v", pending)
	}
}

func TestRelayScriptSubmitsStagedResultThenReoffersNextRound(t *testing.T) {
	fakeDir := t.TempDir()
	fakeBinary := writeFakeGentleAI(t, fakeDir)
	logPath := filepath.Join(fakeDir, "invocations.log")
	repo := t.TempDir()
	prompt := "Refuter round prompt bytes."
	if err := os.WriteFile(filepath.Join(fakeDir, "prompt.txt"), []byte(prompt), 0o600); err != nil {
		t.Fatal(err)
	}
	stateHome := t.TempDir()
	scriptPath := writeRelayScript(t, fakeBinary, stateHome)
	session := filepath.Join(stateHome, "zcode-relay", "sess-1")
	stagedPath := filepath.Join(session, "staged-result.json")
	fakeEnv := map[string]string{
		"FAKE_LOG":         logPath,
		"FAKE_STATUS_JSON": statusFixture(t, fakeDir, lensSubmissionFixture("capture-result", "zcode")),
		"FAKE_PROMPT_FILE": filepath.Join(fakeDir, "prompt.txt"),
	}

	// First Stop: issue the continuation (records the pending submission).
	if _, _, err := runRelayScript(t, scriptPath, fmt.Sprintf(`{"cwd": %q, "session_id": "sess-1"}`, repo), t.TempDir(), fakeEnv); err != nil {
		t.Fatal(err)
	}
	// The model staged its reviewer result; the second Stop must submit it
	// through the exact recorded binding and then offer the next round.
	if err := os.WriteFile(stagedPath, []byte(`{"findings": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := runRelayScript(t, scriptPath, fmt.Sprintf(`{"cwd": %q, "session_id": "sess-1"}`, repo), t.TempDir(), fakeEnv)
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	invocations := strings.Split(strings.TrimSpace(string(log)), "\n")
	submitIndex, statusAfterSubmit := 0, false
	for index, invocation := range invocations {
		if strings.Contains(invocation, "--input="+stagedPath) {
			submitIndex = index
			continue
		}
		if strings.Contains(invocation, "--next-transition=true") && index > submitIndex {
			statusAfterSubmit = true
		}
	}
	if submitIndex == 0 {
		t.Fatalf("relay never submitted the staged result:\n%s", log)
	}
	if !statusAfterSubmit {
		t.Fatalf("relay did not query STATUS after the submission:\n%s", log)
	}
	if _, err := os.Stat(stagedPath); !os.IsNotExist(err) {
		t.Fatalf("staged result survived the submission: %v", err)
	}
	pendingRaw, err := os.ReadFile(filepath.Join(session, "pending.json"))
	if err != nil {
		t.Fatalf("relay did not record the reoffered round: %v", err)
	}
	var pending map[string]any
	if err := json.Unmarshal(pendingRaw, &pending); err != nil {
		t.Fatal(err)
	}
	if pending["issues"].(float64) != 1 {
		t.Fatalf("reoffered pending issues = %v, want a fresh 1", pending["issues"])
	}
	assertStopContinuation(t, stdout, prompt, stagedPath)
}

// TestRelayScriptRefusedStagedResultStaysSilentAndCountsTheAttempt pins the
// refused-submission shape: refused bytes are dropped, the binding stays
// recorded with one counted unproductive continuation for a bounded re-issue,
// and the relay stays silent.
func TestRelayScriptRefusedStagedResultStaysSilentAndCountsTheAttempt(t *testing.T) {
	fakeDir := t.TempDir()
	fakeBinary := writeFakeGentleAI(t, fakeDir)
	logPath := filepath.Join(fakeDir, "invocations.log")
	repo := t.TempDir()
	stateHome := t.TempDir()
	scriptPath := writeRelayScript(t, fakeBinary, stateHome)
	session := filepath.Join(stateHome, "zcode-relay", "sess-1")
	stagedPath := filepath.Join(session, "staged-result.json")
	if err := os.MkdirAll(session, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(session, "pending.json"), []byte(`{"submission":{"operation_token":"capture-result","argument_tokens":["--lineage=review-relay","--input={{value}}"]},"issues":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stagedPath, []byte(`{"malformed admission bytes"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fakeEnv := map[string]string{
		"FAKE_LOG":          logPath,
		"FAKE_STATUS_JSON":  statusFixture(t, fakeDir, lensSubmissionFixture("capture-result", "zcode")),
		"FAKE_PROMPT_FILE":  filepath.Join(fakeDir, "prompt.txt"),
		"FAKE_CAPTURE_FAIL": "1",
	}

	stdout, stderr, err := runRelayScript(t, scriptPath, fmt.Sprintf(`{"cwd": %q, "session_id": "sess-1"}`, repo), t.TempDir(), fakeEnv)
	if err != nil || stdout != "" || stderr != "" {
		t.Fatalf("refused submission = (%q, %q, %v), want silent exit 0", stdout, stderr, err)
	}
	if _, err := os.Stat(stagedPath); !os.IsNotExist(err) {
		t.Fatalf("refused staged bytes survived: %v", err)
	}
	pendingRaw, err := os.ReadFile(filepath.Join(session, "pending.json"))
	if err != nil {
		t.Fatalf("refusal dropped the binding entirely: %v", err)
	}
	if !strings.Contains(string(pendingRaw), `"issues":2`) {
		t.Fatalf("refusal did not count one unproductive continuation: %s", pendingRaw)
	}
}

func TestRelayScriptNeverExceedsThreeUnproductiveIssues(t *testing.T) {
	fakeDir := t.TempDir()
	fakeBinary := writeFakeGentleAI(t, fakeDir)
	logPath := filepath.Join(fakeDir, "invocations.log")
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(fakeDir, "prompt.txt"), []byte("Reviewer round prompt."), 0o600); err != nil {
		t.Fatal(err)
	}
	stateHome := t.TempDir()
	scriptPath := writeRelayScript(t, fakeBinary, stateHome)
	session := filepath.Join(stateHome, "zcode-relay", "sess-1")
	fakeEnv := map[string]string{
		"FAKE_LOG":         logPath,
		"FAKE_STATUS_JSON": statusFixture(t, fakeDir, lensSubmissionFixture("capture-result", "zcode")),
		"FAKE_PROMPT_FILE": filepath.Join(fakeDir, "prompt.txt"),
	}
	payload := fmt.Sprintf(`{"cwd": %q, "session_id": "sess-1"}`, repo)

	for round := 1; round <= 3; round++ {
		stdout, _, err := runRelayScript(t, scriptPath, payload, t.TempDir(), fakeEnv)
		if err != nil || stdout == "" {
			t.Fatalf("round %d = (%q, %v), want a continuation", round, stdout, err)
		}
		pendingRaw, err := os.ReadFile(filepath.Join(session, "pending.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(pendingRaw), fmt.Sprintf(`"issues":%d`, round)) {
			t.Fatalf("round %d pending state = %s", round, pendingRaw)
		}
	}
	stdout, _, err := runRelayScript(t, scriptPath, payload, t.TempDir(), fakeEnv)
	if err != nil {
		t.Fatalf("fourth round exit = %v, want a silent exit 0", err)
	}
	if stdout != "" {
		t.Fatalf("fourth round emitted a fourth unproductive continuation: %s", stdout)
	}
}

func TestRelayScriptNoReviewRoundEmitsNothing(t *testing.T) {
	for _, test := range []struct {
		name       string
		transition map[string]any
	}{
		{name: "fresh target wants a START, not a relay round", transition: map[string]any{"kind": "execute", "reason_code": "fresh_target_ready"}},
		{name: "terminal stop", transition: map[string]any{"kind": "stop", "reason_code": "native_stop_required"}},
		{name: "external collect is not this product's round", transition: map[string]any{"kind": "collect", "reason_code": "lineage_selection_required", "collect": map[string]any{
			"inputs": []any{map[string]any{"capture_operation": "external.select_lineage"}},
		}}},
		{name: "native collect without an artifact submission", transition: map[string]any{"kind": "collect", "reason_code": "correction_plan_required", "collect": map[string]any{
			"inputs": []any{map[string]any{"capture_operation": "review.capture-correction-plan", "submission": map[string]any{
				"operation_token": "capture-correction-plan",
				"argument_tokens": []any{"--lineage=review-relay", "--correction-lines={{value}}"},
				"value":           map[string]any{"slot": "correction_lines", "domain": "positive_correction_lines", "substitution_location": 1},
			}}},
		}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fakeDir := t.TempDir()
			fakeBinary := writeFakeGentleAI(t, fakeDir)
			logPath := filepath.Join(fakeDir, "invocations.log")
			repo := t.TempDir()
			stateHome := t.TempDir()
			scriptPath := writeRelayScript(t, fakeBinary, stateHome)
			fakeEnv := map[string]string{
				"FAKE_LOG":         logPath,
				"FAKE_STATUS_JSON": statusFixture(t, fakeDir, test.transition),
			}

			stdout, stderr, err := runRelayScript(t, scriptPath, fmt.Sprintf(`{"cwd": %q}`, repo), t.TempDir(), fakeEnv)
			if err != nil || stdout != "" || stderr != "" {
				t.Fatalf("no-op round = (%q, %q, %v), want silent exit 0", stdout, stderr, err)
			}
			// The script itself lives under zcode-relay/; a no-op round must
			// not write any per-session state beside it.
			sessionState, _ := filepath.Glob(filepath.Join(stateHome, "zcode-relay", "*", "pending.json"))
			if len(sessionState) != 0 {
				t.Fatalf("no-op round wrote relay session state: %v", sessionState)
			}
		})
	}
}

func TestRelayScriptFailClosedWithoutJqOrBinary(t *testing.T) {
	for _, test := range []struct {
		name   string
		binary string
		strip  string
	}{
		{name: "missing binary", binary: filepath.Join(t.TempDir(), "absent-gentle-ai")},
		{name: "jq unavailable", binary: "/bin/true", strip: "jq"},
	} {
		t.Run(test.name, func(t *testing.T) {
			userHome, stateHome := t.TempDir(), t.TempDir()
			scriptPath := writeRelayScript(t, test.binary, stateHome)
			cmd := exec.Command(scriptPath)
			cmd.Dir = userHome
			cmd.Stdin = strings.NewReader(`{"cwd": "` + t.TempDir() + `"}`)
			if test.strip != "" {
				// A PATH without jq: the relay stays dormant instead of guessing.
				cmd.Env = []string{"PATH=" + filepath.Dir(scriptPath), "HOME=" + userHome}
			} else {
				cmd.Env = os.Environ()
			}
			var stdout bytes.Buffer
			cmd.Stdout = &stdout
			if err := cmd.Run(); err != nil {
				t.Fatalf("fail-closed round exit = %v, want silent exit 0", err)
			}
			if stdout.Len() != 0 {
				t.Fatalf("fail-closed round emitted output: %s", stdout.String())
			}
		})
	}
}

func TestRelayScriptMalformedStatusOrSubmissionEmitsNothing(t *testing.T) {
	for _, test := range []struct {
		name  string
		fixup func(t *testing.T, fakeDir string, env map[string]string)
	}{
		{
			name: "status output is not JSON",
			fixup: func(t *testing.T, fakeDir string, env map[string]string) {
				path := filepath.Join(fakeDir, "bad-status.json")
				if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
					t.Fatal(err)
				}
				env["FAKE_STATUS_JSON"] = path
			},
		},
		{
			name: "submission descriptor lost its placeholder",
			fixup: func(t *testing.T, fakeDir string, env map[string]string) {
				broken := lensSubmissionFixture("capture-result", "zcode")
				inputs := broken["collect"].(map[string]any)["inputs"].([]any)
				inputs[0].(map[string]any)["submission"].(map[string]any)["argument_tokens"].([]any)[8] = "--input=hardcoded"
				env["FAKE_STATUS_JSON"] = statusFixture(t, fakeDir, broken)
			},
		},
		{
			name: "materialize produced nothing",
			fixup: func(t *testing.T, fakeDir string, env map[string]string) {
				if err := os.WriteFile(filepath.Join(fakeDir, "prompt.txt"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fakeDir := t.TempDir()
			fakeBinary := writeFakeGentleAI(t, fakeDir)
			logPath := filepath.Join(fakeDir, "invocations.log")
			repo := t.TempDir()
			stateHome := t.TempDir()
			scriptPath := writeRelayScript(t, fakeBinary, stateHome)
			env := map[string]string{
				"FAKE_LOG":         logPath,
				"FAKE_STATUS_JSON": statusFixture(t, fakeDir, lensSubmissionFixture("capture-result", "zcode")),
				"FAKE_PROMPT_FILE": filepath.Join(fakeDir, "prompt.txt"),
			}
			test.fixup(t, fakeDir, env)

			stdout, _, err := runRelayScript(t, scriptPath, fmt.Sprintf(`{"cwd": %q, "session_id": "sess-1"}`, repo), t.TempDir(), env)
			if err != nil || stdout != "" {
				t.Fatalf("malformed round = (%q, %v), want silent exit 0", stdout, err)
			}
			if _, err := os.Stat(filepath.Join(stateHome, "zcode-relay", "sess-1", "pending.json")); !os.IsNotExist(err) {
				t.Fatalf("malformed round left pending state: %v", err)
			}
		})
	}
}

func TestRelayScriptSanitizesSessionIdentifier(t *testing.T) {
	fakeDir := t.TempDir()
	fakeBinary := writeFakeGentleAI(t, fakeDir)
	logPath := filepath.Join(fakeDir, "invocations.log")
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(fakeDir, "prompt.txt"), []byte("Reviewer round prompt."), 0o600); err != nil {
		t.Fatal(err)
	}
	stateHome := t.TempDir()
	scriptPath := writeRelayScript(t, fakeBinary, stateHome)
	fakeEnv := map[string]string{
		"FAKE_LOG":         logPath,
		"FAKE_STATUS_JSON": statusFixture(t, fakeDir, lensSubmissionFixture("capture-result", "zcode")),
		"FAKE_PROMPT_FILE": filepath.Join(fakeDir, "prompt.txt"),
	}

	payload := fmt.Sprintf(`{"cwd": %q, "session_id": "../../../evil"}`, repo)
	if _, _, err := runRelayScript(t, scriptPath, payload, t.TempDir(), fakeEnv); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stateHome, "zcode-relay", "..", "evil")); !os.IsNotExist(err) {
		t.Fatalf("session identifier escaped the relay state directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stateHome, "zcode-relay", ".._.._.._evil", "pending.json")); err != nil {
		t.Fatalf("sanitized session state missing: %v", err)
	}
}

func TestRelayScriptFallsBackToProcessWorkingDirectory(t *testing.T) {
	fakeDir := t.TempDir()
	fakeBinary := writeFakeGentleAI(t, fakeDir)
	logPath := filepath.Join(fakeDir, "invocations.log")
	repo := t.TempDir()
	stateHome := t.TempDir()
	scriptPath := writeRelayScript(t, fakeBinary, stateHome)
	fakeEnv := map[string]string{
		"FAKE_LOG":         logPath,
		"FAKE_STATUS_JSON": statusFixture(t, fakeDir, lensSubmissionFixture("capture-result", "zcode")),
		"FAKE_PROMPT_FILE": filepath.Join(fakeDir, "prompt.txt"),
	}

	if _, _, err := runRelayScript(t, scriptPath, `{"session_id": "s"}`, repo, fakeEnv); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(log), repo+"|") {
		t.Fatalf("relay did not fall back to the process working directory:\n%s", log)
	}
}
