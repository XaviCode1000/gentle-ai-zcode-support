# ZCode native adapter (feat/zcode-agent)

Native gentle-ai adapter for ZCode (z.ai), following the shared adapter
contract. Working repo: /home/xavi/Projects/AI/zcode_gentle-ai.

## Specs

- S1: "si arrancamos pero el trabajo se hace dentro de la siguiente carpeta:
  /home/xavi/Projects/AI/zcode_gentle-ai" — all work happens in this
  working repo, on branch feat/zcode-agent.
- S2: "que opinas si glonamos el repositorio oficial y actulizamos el
  binario a zcode y lo utilizamos directamente, sin utilizar el binario
  global" — goal: build a local gentle-ai binary with native ZCode support
  (working vehicle), without disturbing the global binary or its state.
- S3: Approved recommendation being executed: the fork's only legitimate use
  is as the development vehicle for an upstream PR (former issue #945 —
  CLOSED as status:needs-design, so NO PR can open against it; upstream
  path requires a new canonical issue, which needs explicit user
  authorization to publish). NOTE (2026-11-16): L5 withdrew the upstream
  PR path; S3's issue-authorization clause is retired.
- S4: "porque corren en identidad claude-code y no de zcode ? porque no lo
  anadimos en nuestro binario?" — reviews driven from ZCode must run with
  zcode identity, implemented natively in the working binary.
- S5: Transport family: host-mediated relay via ZCode hooks (verified
  2026-11-18 against official ZCode docs: exactly 7 hook events incl.
  Stop, which "may request continuation (up to three times)";
  additionalContext injection proven by the SessionStart probe). No
  headless CLI surface exists and none is required.
- S6: The compiled review boundary admits zcode only with a compiled
  transport: registeredRuntimeIdentities opens for zcode together with
  the wiring, and every parity/contract guard passes.
- S7: Host-side mediation: ledger commands (review status/capture-*)
  execute inside the hook process; the model produces review content
  only.
- S8: Lens sequencing obeys `review status --next-transition` within the
  3-continuation limit per stop.

## Tasks

- T1: Clone official repo into the work folder, branch feat/zcode-agent. [done]
- T2: Map the adapter contract: interface.go/factory.go/registry.go
  registration points, the claude + hermes adapter templates, the
  adapter_forbidden_construction_guard_test.go minimality guard, and the
  review-transport runtime list (reviewerprovider/runtimes.go). [done]
- T3: Write internal/agents/zcode/ skeleton mirroring the openclaw template
  (smallest adapter); pass the forbidden-construction guard; godoc on new
  surface. [done — claims: Skills/SystemPrompt/MCP; subagents, commands,
  output styles dormant]
- T4: Register zcode in model/types.go, capabilitymanifest featureClaimsByAgent,
  factory.go (import + defaultAgentIDs + switch), catalog/agents.go,
  system/config_scan.go knownAgentConfigDirs, docs/agents.md (table +
  guidance bullet), README badge 18→19. [done]
- T5: go build ./... clean, gofmt clean, go test ./... 85 packages ok 0 fail. [done]
- T6: (blocked, user-owned) upstream issue decision for the PR path. #945 is
  CLOSED (status:needs-design) — a new canonical issue is required, needs
  explicit user authorization to publish.
- T7: file subagents with embedded assets + slash commands. [done — commit
  8e56d7540: internal/assets/zcode/agents/{jd-fix-agent,jd-judge-a,
  jd-judge-b}.md generated from claude sources with ZCode-native
  frontmatter (disallowedTools, no model placeholder), all:zcode embed,
  NativeAgentManifest zcode entry (jd-only, cursor precedent), manifest
  claims SlashCommands+FileSubAgents true, CommandsDir ~/.agents/commands,
  SubAgentsDir ~/.zcode/agents, EmbeddedSubAgentsDir zcode/agents.
  go test ./... 85 packages ok.]
- T8: Output styles — REJECTED by design, never claim. Evidence: the
  persona writer (internal/components/persona/inject.go:497-551) would
  write output-style files into a dir ZCode never loads AND inject an
  unknown outputStyle key into ZCode settings.json — a lie in the settings
  file, not merely unused.
- T10: Configuration audit against the official ZCode configuration guide
  (zcode-configuration-guide 0.3.0), user-requested. Findings: (a) output
  styles CONFIRMED unsupported — the guide states plugin outputStyles fields
  are "recorded but not executed"; dormant claim stays. (b) SettingsPath was
  wrong (~/.zcode/settings.json does not exist) — corrected to
  ~/.zcode/cli/config.json, the real user configuration file. (c) MCP HAZARD:
  ~/.agents/mcp.json is only a compatibility fallback — the client reads
  ~/.zcode/cli/config.json mcp.servers first and ignores the fallback when
  that scope has any servers (user's real config.json already carries 6).
  Keeping StrategyMCPConfigFile+fallback for now; a native slice needs a new
  MCP strategy writing nested mcp.servers into config.json (JSONC-safe) —
  no existing strategy handles that shape (mcp/inject.go dispatch). (d)
  Subagents from ~/.zcode/agents/*.md are not in the guide's resource table
  but are empirically proven (Settings > Subagents GUI exists; 12 user-scope
  agents load in live sessions). (e) Skills/commands ~/.agents paths are
  documented user-scope locations; .zcode paths take precedence if the user
  adds same-named resources there (desirable: user config wins). (f) Upstream
  renamed the workflow to ODD; "SDD" survives only as legacy naming
  (legacyassets/sdd_agents.go, cli/run.go compat strings).
- T11: Native MCP slice (user-approved option A). [done — commit 6ebbcf085:
  model.StrategyMergeIntoUserConfig writes servers into the nested
  mcp.servers key of ~/.zcode/cli/config.json preserving hooks/plugin
  state/user servers; refuses malformed or comment-bearing bases (strict
  JSON check) instead of degrading to an empty document; engram registration
  + command recovery use the same nested shape (shared with OpenClaw);
  uninstall removes nested entries; 4 behavioral tests in
  mcp/zcode_config_test.go; codegraph table entry (excluded — native wiring
  is a future slice); agentguidance counts (19 agents, 17 non-Pi clients)
  and zcode/capable+zcode/small baseline variants; routing + baseline
  goldens regenerated. Full suite: 87 packages ok; the only 2 failures
  (TestEngramPathGuidanceDefault, TestUserFrozenLockAcquisition) are
  pre-existing environment-dependent — proven identical on a clean worktree
  of 3ea08cdfb.]
- T12: CodeGraph native wiring via reconciled strategy. [done: contract
  flipped to reconciledCompatibility (no upstream zcode target — local
  writer); zcode_codegraph.go Reconcile/Needs: canonical entry (codegraph +
  serve --mcp) merged into nested mcp.servers, user-owned entries of any
  spelling never rewritten, malformed config refused; hooked into both
  tool.go flows; 3 behavioral tests green.]
- T13: GLM model picker. [done — commit 45ef37f48. UNCERTAINTY RESOLVED
  first: ZCode honors model: frontmatter per official spec
  (zcode.z.ai/en/docs/subagents) + shipped zcode-plugins-official
  visual-judge definitions (model: account:<plan>/GLM-5.3-Flash,
  thoughtLevel). Design: assignments are literal strings, NO upstream alias
  table (ids are account/plan-dependent); "" or inherit omits the model:
  line (inherit semantics); TUI picker mirrors Kiro (preset Inherit +
  per-role custom mode); plumbing mirrored through selection, TUI
  overrides, app applyOverrides/persist, cli install+sync state, and
  reviewassets render via zcodeModelResolver. Suite: 87 packages ok, only
  the 2 known environment failures. Worker also root-caused
  TestEngramPathGuidanceDefault: reads real GOBIN without t.Setenv.]
- T15: code-mode skill. [done — commits 6f2093ff0 + 82382e69a. Embedded
  skill adapted from the Kastalien research code-mode reference
  (skillsdirectory): client-side chaining guidance (one script, final
  results only, consent bar never lowered, no secrets, bounded execution,
  MCP stdio JSON-RPC pattern) + secondary server-design section
  (search/execute meta-tools). Registered as foundation skill (SkillID,
  catalog, presets, picker label, goldens, row counts). Guard caught my
  first attempt placing it in contributorSkills — foundation is correct.
  Deployed to ~/.agents/skills/code-mode/ by the rebuilt binary. Suite:
  87 ok + 2 env failures.]
- T16: two-managers conflicts resolved in the sync script: (a) sync now
  preserves the binary's gentle-ai:orchestrator section verbatim on every
  regeneration (it had silently dropped it twice); (b) sync excludes the
  binary-owned jd-* from subagent generation (BINARY_OWNED set); odd-rdd
  block removed from AGENTS.md per user decision. Final AGENTS.md: 689
  lines, sync blocks + binary orchestrator coexisting, 0 warnings.
- T14: (rebuild + reinstall) dev binary must be rebuilt and install re-run
  so the jd agents land with model placeholder resolved (model line absent
  under inherit default). — the SDD model
  picker is OpenCode-runtime-driven (internal/tui/screens/model_picker.go);
  per-agent pattern exists (claude_model_picker.go etc.) but needs a
  zcode-native discovery surface.
- T17: Two-homes state isolation. [done — the dev binary's `install --agent
  zcode` had registered zcode into the SHARED ~/.gentle-ai/state.json, so the
  global stable binary (4.3.1, no zcode adapter) failed every plain
  `gentle-ai sync` with `agent "zcode" is not supported in MVP` (apply-time
  only; --dry-run plans without building adapters). Fix: shared state
  restored verbatim from state.json.bak-pre-zcode-20261106-013245 (extra
  backup bak-pre-restore-20261106-191359); clone state seeded at
  GENTLE_AI_HOME=~/.gentle-ai-zcode carrying the same settings
  (full-gentleman, rdd on, codegraph) with installed_agents pruned to
  [zcode]; gentle-ai-zcode-rebuild now exports GENTLE_AI_HOME and backs up
  the isolated state instead of the global one. Verified: global sync
  --dry-run lists 5 agents (no zcode) and real `gentle-ai sync` exits 0;
  isolated `sync --agent zcode` re-applies cleanly (exit 0, state records
  the current dev build). The replica layer (gentle-ai-zcode-sync + probe)
  intentionally keeps tracking the GLOBAL binary version: it replicates
  from opencode/codex sources that change on global updates. Manual use is
  covered by the wrapper ~/.local/bin/gentle-ai-zcode (execs the dev binary
  with the isolated home baked in; overrides GENTLE_AI_ZCODE_REPO and
  GENTLE_AI_ZCODE_HOME), so hand-invoked commands cannot touch ~/.gentle-ai.]

- T18: Realignment with upstream 4.5.1 + rebuild hardening. [done —
  origin/main moved 131 commits (4.3.x→4.5.1); commit-by-commit rebase
  conflicted (agentguidance goldens), user chose squash: one commit
  bed1e08dd "feat(agents): add ZCode (z.ai) agent adapter" on 1ab243ca4
  (backup ref feat/zcode-agent-backup holds the 9-commit history). Goldens
  regenerated with -update; go build clean. Rebuild script fixes: (a) test
  step runs with GENTLE_AI_HOME unset in a subshell — the override broke
  ~25 state-path/enrollment tests; (b) post-install state prune to
  installed_agents=[zcode] — 4.5.x install detects and registers other
  machine agents (claude-code) in the isolated home (no claude files were
  written: ~/.claude/AGENTS.md does not exist, shared skills/gga mtimes
  untouched); (c) bare `sync --dry-run` guard — fails unless it lists
  exactly zcode; (d) JDMODEL grep -l under pipefail+set -e killed the
  script silently when jd-* have no model lines — guarded with || true.
  Final: suite 87 packages ok (3 environment failures allowlisted with
  provenance, incl. TestRuntimeCatalogDiscoveryIgnoresStaleProjectResults,
  proven failing on a clean origin/main worktree); install isolated;
  AGENTS.md 756 lines, orchestrator intact, sync warnings 0,
  sync-without-agent lists only zcode.]

- T19: ZCode host-relay review transport (S4-S8). [route: mapping done by
  read-only explorer (2026-11-18); implementation delegated per unit.
  MAPPING EVIDENCE: the reusable template is the PI MATERIMIZE/SUBMIT pair,
  not review_stop_hook.go (that is a Claude-only reminder hook). Compiled
  transport table internal/cli/review_transport_capability.go:44-63;
  handshake env gates START/STATUS only (70-72, 155-195); capture eligibility
  derives from bound transaction + manifest (312-323). Capture admission is
  single-sourced in Go: internal/cli/review_artifact.go:143-403 (materialize
  314-327; --input submission ONLY for pi_host_relay 216-219; strict decode
  600-611; payload pre-check 110-126), review_provider.go:83-99, contract
  budget reviewerprovider/contract.go:172-192. Transition driver:
  review_next_transition.go:223-470 (collect renders one input per uncaptured
  lens in order; refuter 374-376; correction 428-434; validation 389-402;
  acknowledge 325-331). Three synchronized closed lists to extend:
  reviewerprovider/runtimes.go:11-16, capabilitymanifest/manifest.go:162-172
  + 190-200, review_transport_capability.go:155-195 + 197-202. Tests to
  extend: review_transport_capability_test.go (TestImmutableReviewRuntimeMatrix
  19-54, TestImmutableReviewRuntimeCapabilityIsClosedCatalogSet 56-82),
  capabilitymanifest/manifest_test.go (wantManifestDigests needs a zcode row
  with computed canonical digest; "17 non-Pi" pin at 330-332),
  reviewerprovider/contract_test.go:150-183. Zcode config writer precedent:
  adapter.go:104-116 (SettingsPath ~/.zcode/cli/config.json +
  StrategyMergeIntoUserConfig). DESIGN: zcode_host_relay twin of pi
  materialize/submit; the hook script is the host (Stop → status
  --next-transition → materialize → additionalContext continuation; raw
  bytes → --input); ledger persists across stop-chains so the ≤3 continuation
  budget advances lenses asynchronously; hook written by the binary with a
  reconciled strategy (T12 precedent) + managed-asset provenance;
  zcode-sync replica never touches hooks (verified in its header).
  T19a REGISTRATION: done — commit 192d656df (2026-11-18, 6 files +88/-18):
  zcode is the 5th runtime (runtimes.go, both exposure maps Advertised,
  AgentZcase switch with transport zcode_host_relay gated by handshake env
  GENTLE_AI_ZCODE_RELAY_CONTRACT="gentle-ai.zcode-relay/v1" — fail-closed
  until the wiring unit's host declares it); canonical zcode manifest digest
  computed (sha256:2f7a50259ee50864b8b5a50f7464bf31c0c1cd49b08ef6ab94e179273f2b8abf,
  cross-confirmed by two independent digest tests); non-Pi pin 17→18; new
  TestZcodeHostRelayContractHandshakeGatesAdmission; parity test
  TestRegisteredRuntimeIdentitiesMatchCompiledTransportBoundary forces env
  declarations inside the test. RED observed per rule (writer report);
  parent spot check: build + 4 explicit tests ok + diffstat = exactly the
  6 allowed surfaces. Remaining: T19b capture wiring (bound-capability
  admission, materialize/submit rendering, in-process refusal), T19c
  hook host component (reconciled config strategy + managed assets).
  T19b CAPTURE WIRING: done — commit c9981c521 (7 files +386/-43):
  reviewCaptureBoundRuntimeCapability admits pi+zcode from bound transaction
  (handshake env = optional witness, never the gate — #4256 semantics
  extended); reviewProviderHostRelayMaterializeRuntime matches both host
  relays so status --next-transition renders zcode collect for
  reviewer-result/refuter/validation (correction needs nothing: no --agent
  flag); zcode refuses in-process; materialize + --input allowlist admits
  zcode. RED observed ×7 (exact failures); differential vs base 192d656df:
  28 pi guards byte-identical. Parent spot check: build + 4 test families
  ok (-count=1) + diffstat = exactly the 7 surfaces. NAMED GAP for T19b2:
  internal/cli/review_provider_role_capture.go:138 literally compares
  pi_host_relay → capture-refuter/capture-validation still refuse zcode
  (fail-closed deterministic). T19c hook host component remains.
  T19b2 ROLE-CAPTURE WIDEN: done — commit c14b9e4da (2 files +150/-5): the
  :138 gate admits reviewImmutableTransportZcodeHostRelay beside PiHostRelay;
  3 zcode refusal rows + 3 lifecycle twins in review_provider_role_materialize_test.go
  (refuter materialize prints raw bytes capturing nothing; refuter --input
  closes with StateCorrectionRequired; validation --input closes with
  StateApproved burning the authority). RED observed ×5; differential vs
  c9981c521: 29 guards byte-identical. Parent spot check: build + role family
  ok (-count=1) + diffstat = exactly the 2 added surfaces. S6 COMPLETE, S7
  COMPLETE ledger-side. Remaining: T19c hook host component; T19d adapter
  wiring + docs.
  T19c HOOK HOST: done — commit 15761bbc0 (new package
  internal/components/reviewrelay + script asset internal/assets/zcode/hooks/review-relay.sh,
  POSIX sh 241 lines): reconciled hooks strategy for ~/.zcode/cli/config.json
  (user entries preserved, malformed refused, enabled:false never flipped,
  enabled absent → set true once), script bakes owning-binary path +
  isolated home + relay contract, drives rounds off review status
  --next-transition, continuation ≤3 per binding tracked per session, every
  failure path silent exit 0, jq = dormant no-op without it. Fake-binary
  e2e harness caught 4 real script bugs pre-runtime. 19/19 package tests.
  T19d CLOSE: done — commit 9774a111b (8 files +206/-13): RDD closed set in
  internal/model/rdd.go gains zcode (membership table row in rdd_test.go),
  agentguidance testdata regenerated (routing digest + module baseline — the
  generic orchestrator asset's model-small section gained the defect-handoff
  block and Review Execution Contract + Cost and Context Balance sections,
  mirroring capable verbatim, leak sweeps prove non-RDD variants strip them),
  docs/agents.md sentence flipped, reviewrelay wired as zcodeReviewRelaySyncStep
  in internal/cli/sync.go (gated ScopeGlobal && zcode selected, snapshot+rollback
  mechanics mirroring the codegraph step). Verification observed: build ok,
  gofmt clean, model+reviewrelay ok, agentguidance FULL suite ok (13.3s incl.
  leak sweeps), cli TestSync|TestZcode|TestImmutableReview|TestZcodeHostRelay|
  TestRDDRuntimeSet ok. Two surface adjudications by parent (model/rdd.go +
  rdd_test.go; assets/generic/orchestrator.md — the brief misattributed the
  set's home; both fixes verified in scratch before approval). FOLLOW-UP
  CANDIDATE (not this slice): communitytool.ReconcileZcodeCodeGraph (T12) has
  no production caller — the codegraph sync step covers only opencode/pi
  flows; audit separately. Final seam check (rebuild real + hook verification)
  recorded in ## Log.
  T19 SEAM CHECK + CLOSE: done (2026-11-19) — upstream moved again (12
  commits, 4.6.0 release): squash-rebase resolved with ONE golden conflict
  (module baseline, upstream side + -update regen), squashed as 62d50f0df
  "feat(agents): add ZCode adapter and native review transport" on 08317b958.
  Full suite gate caught ONE new real gap: docs/architecture.md components
  tree missing reviewrelay (internal/app/docs_inventory_test.go
  TestComponentTreesMatchPackages) — fixed e68f58f16. Final rebuild: suite
  88 packages ok (only the 3 proven environment failures), install isolated,
  prune held, AGENTS.md 905 lines / 2 orchestrator markers, bare sync lists
  only zcode. HOOK LANDED: ~/.zcode/cli/config.json hooks.events.Stop has
  the canonical entry (command ~/.gentle-ai-zcode/zcode-relay/review-relay.sh,
  type process, timeoutMs 60000); script 0o755 with owning-binary path,
  isolated home and relay contract baked; jq present → relay ACTIVE.
  Rebuild script gained the real binary sync in step 7 (install does not run
  sync steps; only the dry-run verification had run before — the hook never
  landed until the real sync ran). INCIDENT (honest record): one manual
  binary invocation ran WITHOUT GENTLE_AI_HOME (parent error, the wrapper
  exists to prevent exactly this) → dev version/digest/last_synced leaked
  into the shared state (installed_agents survived: --agent sync does not
  register); global 4.6.0 real sync self-healed (EXIT 0, version 4.6.0, no
  zcode). UNPROVEN AT RUNTIME (honest): the Stop continuation output shape
  against a live client — behavior proven by the fake-binary harness with a
  pinned one-line fallback if the strict validator rejects
  hookSpecificOutput on Stop; first real review will prove it.

## Log

- L1: "que opinas si glonamos el repositorio oficial y actulizamos el
  binario a zcode y lo utilizamos directamente, sin utilizar el binario
  global, es posible hacerlo ?" — answered: possible; recommended as
  upstream-PR vehicle only; receipts stay in the untouched global store.
- L2: Cloned upstream 3ea08cdfb, branch feat/zcode-agent created. #945
  found CLOSED (status:needs-design) — no approved issue exists; local
  development authorized by S1, PR path gated by S3.
- L3: Skeleton complete. Template = openclaw. Registration points proven by
  the repo's own parity guards (they caught every omission on first run):
  docs/agents.md table + README badge (TestAgentsDocMatchesCatalog,
  TestReadmeAgentsBadgeMatchesCatalog), factory_test want list
  (TestDefaultRegistrySupportedAgentsMatchesFactoryAgents), and
  system/config_scan.go knownAgentConfigDirs
  (TestScanConfigsAgreesWithAdapterGlobalConfigDir). Zcode stays dormant on
  review transport by design: reviewerprovider/runtimes.go untouched,
  capability manifest contracts default to dormant for new agents.
  Real-machine paths used: ~/.zcode (config + AGENTS.md),
  ~/.agents/skills, ~/.agents/commands, ~/.agents/mcp.json (verified
  mcpServers top-level key).
- L4: "tenemos un problema, porque al ejecutar gentle-ai sync, nuestro
  binario interfiere, debemos dejar nuestro gentle-ai global limpio y
  unicamente utilizar nuestro clon con zcode" — the interference was shared
  state, not runtime: resolved with two homes (global keeps ~/.gentle-ai,
  clone owns ~/.gentle-ai-zcode via GENTLE_AI_HOME). User chose
  restore-from-backup over clone-binary uninstall.
- L6: After the global 4.5.0 update ("Sigue funcionando todo igual para
  nosotros o hay que actualizar nuestro binario?"), user approved
  realignment ("ok correlo") and chose squash-rebase over commit-by-commit.
  Upstream interaction stays user-owned; the rebuild script's fetch is the
  designed local update path.
- L7: "creo que si se puede hacer en zcode como los demas agentes" +
  "OK, Abre el slice T19 en el clon" (2026-11-18) — user approved the
  slice after the hooks-surface verification (Stop continuation ≤3,
  additionalContext, host-mediated ledger commands).
- L8: LIVE TRANSPORT SMOKE (2026-11-19, user-directed "commitea y luego
  pruebalo"): committed 6eeb59dda (task doc), then drove the real chain
  with the rebuilt binary. PROVEN LIVE with zcode identity: (1) hook cold
  path — real binary, no pending review → silent exit 0; (2) fail-closed
  handshake — START without GENTLE_AI_ZCODE_RELAY_CONTRACT refuses with
  typed envelope immutable_review_transport_unsupported, mutation
  not_started; (3) negotiated ledger flow — status --next-transition
  renders the schema-bound intended-untracked-selection collect (bin/
  excluded via the exact v1 JSON), then fresh_target_ready START binding;
  (4) typed consent envelope consent/v3 surfaced losslessly, user answered
  granted, --consent granted froze the candidate; (5) budget doctrine LIVE —
  the 73-file/4.5k-line candidate (278KB diff) refused with
  lens_context_budget_exceeded, cause prescribes chained smaller reviews
  (ApprovedRuntimeContextBudget = 200KiB, MaxFrozenCandidateDiffBytes =
  4MiB); (6) reduced candidate (docs-only, 1 path) STARTed and CLOSED
  approved with zcode identity. NOT live-proven yet: multi-lens capture
  rounds (materialize → model content → --input → advance) — needs a real
  under-budget CODE candidate; every under-budget candidate on this branch
  is docs-only (auto-approved). When the next code slice lands, review it
  in ≤200KB chained scopes and the capture rounds run for real. OPERATOR
  NOTES: the ledger renders "gentle-ai" as the program name — the host
  substitutes the baked binary path (running the global binary verbatim
  fails with unsupported zcode, correctly); two manual invocations ran
  without GENTLE_AI_HOME (self-healed via global sync, see incident in
  T19 SEAM CHECK) — the wrapper exists for this.
- L5: User decision: forget upstream (Gentleman-Programming) completely —
  the agent must never query, reference-hunt, or interact with upstream;
  the user handles upstream personally (they filed the dry-run/apply
  inconsistency bug themselves). T6 is withdrawn: the clone is a local-only
  development vehicle, no upstream PR intent.
