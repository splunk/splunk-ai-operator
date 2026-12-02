# MPR-196 validation record

Scope: the reusable AI Tier LLM and Splunk MCP test fixture described in
[mpr-196-fixture.md](mpr-196-fixture.md), with its consumer handoff in
[mpr-196-handoff.md](mpr-196-handoff.md). Design source: the Agent-Runtime / AI-Tier Integration ERD
(Confluence 1080352114691), §8.5, §14.4.1, §14.4.2 and §14.4.4. Everything ran on fullfeature-dev
first with the operator built from `ai-agent-runtime` at 30fbdd0, then retested on 2026-12-02 with the
operator from 281b7eb, which fixes MPR-282, 283, 284 and 286, and the MPR-188 revision 6 runtime and
carrier candidates (pins below). The branch is now based on 82ceee0 (MPR-287 fix) and carries the MPR-288 fix.

Sub-tasks: MPR-260 (fullfeature with the hosted LLM) and MPR-261 (cpuOnly with an internal and an
external LLM). Their Jira comments hold the same evidence.

## Completion criteria

| # | Criterion | Implementation | Evidence |
|---|---|---|---|
| 1 | Inventory: cluster/namespace, Kubernetes and network boundary, CPU/GPU capacity, model identity and artifact digest, MCP endpoint identity, auth method, Secret references, allowed paths; public egress denied or accounted for | [mpr-196-fixture.md](mpr-196-fixture.md) "Inventory" and "Network boundary"; [pins.env](../../tools/agent-runtime-fixture/pins.env) | public egress from the AgentRuntime, SLIM and LLM pods blocked ([initial runs](validation/mpr-196-initial-runs.txt) section 4, every `check.sh` run); node egress accounted for in the fixture doc |
| 2 | A supplied sample LLM from offline artifacts; cpuOnly reaches it as a BYO endpoint without a GPU; fullfeature reaches its hosted model on GPU; direct probes return nonempty answers with model identifiers and timing | cpuOnly: llama.cpp + Qwen3-4B on a CPU worker, both pulled by digest from the private registry (the model as an image volume), plus the hosted `gpt_oss_20b` as the external BYO endpoint. fullfeature: hosted `gpt_oss_20b` on the GPU worker | `check.sh` LLM lines: `qwen3-4b` reply `fixture-ok` 0.38 s, `gpt_oss_20b` reply `fixture-ok` 0.12 s, with token counts ([rebuild](validation/mpr-196-cpuonly-rebuild.txt), [fullfeature](validation/mpr-196-fullfeature-check.txt)) |
| 3 | Real Splunk MCP test identity with a least-privilege Secret; direct initialization/tool discovery or a safe read-only tool succeeds; unauthorized or invalid credentials fail; credentials absent from logs and the manifest | user `mpr196-mcp`, role `mpr196_mcp_reader` (index `mpr196_fixture` only, no `mcp_tool_admin`); token only in Secret `ai-platform/mpr196-splunk-mcp`; [probes/mcp_probe.py](../../tools/agent-runtime-fixture/probes/mcp_probe.py) | no token 401, invalid token 401, valid token without `mcp_tool_execute` 403; `initialize` 200, `tools/list` 200 with 28 tools; `splunk_run_query` count 5; `_internal` 0 rows; `outputlookup` refused; token search over all pod logs, the operator log and the captures: 0 matches. No fixture file holds a credential value |
| 4 | Model and MCP reachable from where ai-agent-runtime runs, under MPR-205's policy; DNS, TLS trust and port requirements documented; a failed dependency surfaced as an explicit fixture blocker | every probe runs inside the AgentRuntime pod, under the operator's `<svc>-network` policy; cpuOnly also under the fixture's default-deny; [check.sh](../../tools/agent-runtime-fixture/check.sh) prints `FIXTURE BLOCKER: <check>` and exits 1 | both profiles `FIXTURE HEALTHY`; the cpuOnly AgentRuntime reaches only its 4 declared peers, other in-cluster targets blocked ([initial runs](validation/mpr-196-initial-runs.txt) section 5); negative test below. DNS, ports and the Splunk MCP TLS exception: fixture doc "Network boundary" |
| 5 | Rebuild from documented pinned artifacts and configuration without public downloads or one-off manual edits; teardown/reset removes only test-owned state and preserves shared/customer data | [cpuonly/setup.sh](../../tools/agent-runtime-fixture/cpuonly/setup.sh), [fullfeature/setup.sh](../../tools/agent-runtime-fixture/fullfeature/setup.sh), [reset.sh](../../tools/agent-runtime-fixture/reset.sh); private ECR repositories `ml-platform/llama-cpp-server` and `ml-platform/mpr196-llm-model` (immutable tags) | [rebuild run](validation/mpr-196-cpuonly-rebuild.txt): reset, rebuild and check in 282 s; every AI Tier image pulled by digest from ECR, model sha256 verified inside the pod, no PVC; the fullfeature platform generation and four `ai-platform` Secrets (the MCP Secrets, `splunk-issuer-ca`, `fullfeature-postgres`) unchanged across reset and rebuild. `fullfeature/setup.sh` is idempotent (below) |
| 6 | Handoff record for MPR-194/MPR-198: endpoint references, safe test identity, model name, MCP tool identifier, prerequisite check, expected health signal; no credential value; which OS/profile runs may reuse the fixture | [mpr-196-handoff.md](mpr-196-handoff.md) | — |

## Runs

| Run | Result |
|---|---|
| `check.sh fullfeature --agent` (2026-12-02) | 21 PASS, `FIXTURE HEALTHY: fullfeature`; agent run with `gpt_oss_20b`: `splunk_run_query` success, Splunk count 5, answer "…is **5**." |
| `reset.sh cpuonly` + `cpuonly/setup.sh` + `check.sh cpuonly --agent` (2026-12-02) | 27 PASS, `FIXTURE HEALTHY: cpuonly`; agent runs: internal `qwen3-4b` 30.9 s, external `gpt_oss_20b` 3.7 s, both with Splunk count 5 |
| `fullfeature/setup.sh` on the live platform | idempotent: AIPlatform generation 3, AIService generations (agentruntime 5, saia 3, slim 4) and runtime Deployment generation 370 identical before and after |
| Negative: internal LLM scaled to 0, then `check.sh cpuonly` | `FAIL internal LLM … Connection timed out`, `FIXTURE BLOCKER: internal LLM …`, exit 1; LLM restored. This run also showed the deployment check passing with 0 replicas; it now requires an available replica |
| Requests and responses | [validation/mpr-196-agent-runs.txt](validation/mpr-196-agent-runs.txt): the three runs above, request and full stream (token masked) |
| `splunk/mcp-secrets.sh` rerun (2026-12-02, token renewal) | new tokens minted and the three Secrets rewritten; both `check.sh --agent` runs `FIXTURE HEALTHY` with them. The first rerun showed that `splunk-setup.sh` re-ingested the 5 fixture events (count 10, `check.sh` failed by name); the 5 duplicates were removed (a temporary `can_delete` user, deleted afterwards) and the script now ingests only into an empty index. A second rerun kept the count at 5 |
| Codex review of PR #303 (2026-12-02), 4 findings, all fixed | (1) re-ingestion on token renewal: the fix above. (2) `mcp-secrets.sh` could overwrite working Secrets with empty tokens when minting failed: tokens are now read and checked before any Secret is written, and `splunk-setup.sh` exits 1 when a token is missing. A fake-`kubectl` test showed the old version exiting 0 with 3 Secrets overwritten; the new version exits 1 with none written, for a failed setup, a failed read and an invalid token. (3) cpuOnly SLIM was unreachable: the fixture's default-deny blocked all SLIM ingress, and `check.sh` missed it because the agent runs call the runtime on loopback. Confirmed live: Splunk (AITK) → cpuOnly SLIM timed out. Added `fixture-slim-ingress` (Splunk pod only, port 8080) and a `check.sh` reachability check: SLIM now answers from Splunk, the Ray head is still blocked, and removing the rule makes the check fail by name. (4) the public-egress probe treated an HTTP error response as blocked: reproduced with a local HTTP 403 server, fixed. Both `check.sh --agent` runs `FIXTURE HEALTHY` afterwards (22 and 28 PASS) |
| Bug-fix retest (2026-12-02), operator `ai-agent-runtime` 281b7eb, runtime/carrier candidates revision 6 | [validation/mpr-196-bug-retest.txt](validation/mpr-196-bug-retest.txt). MPR-283: the new preflight passes with `caCertRef`, fails by name without it (exit 1), passes after restore. MPR-282: with the workaround removed from both platforms the operator renders `AGENT_LOADERS` (`agent-builder`, `mltk`), no `AGENT_MODULE`; a custom feature value is rendered once and wins. MPR-284: removing the features leaves no owned object after 2 s and logs no `networkPolicy` error. MPR-286: cpuOnly with the ticket's `endpoint` + `secretRef` is Ready without a HEC Secret. Fixture rerun without workarounds: clean cpuOnly rebuild 28 PASS in 204 s, fullfeature 22 PASS, `fullfeature/setup.sh` idempotent, negative test fails by name. The first rebuild exposed a fixture race (checks ran before SLIM served); both setup scripts now wait for `AgentRouteAvailable` |
| MPR-288 fixes (2026-12-02), operator a3e0893 (`ai-agent-runtime` 82ceee0, with the MPR-287 fix, + the SLIM and AgentRuntime fixes) | [validation/mpr-288-cluster.txt](validation/mpr-288-cluster.txt). Removing the features, four platform deletions (background and foreground propagation) and a reset logged no SLIM or runtime deletion error; the SLIM early exit fired at each. The first round (SLIM fix only) found the runtime error for a platform deleted with background propagation, fixed in a3e0893. MPR-287 verified: no schema-wait or status-persist ERROR. Clean cpuOnly rebuild 28 PASS, fullfeature 22 PASS |
| First build (2026-11-30) | [validation/mpr-196-initial-runs.txt](validation/mpr-196-initial-runs.txt): images, health, egress, least privilege, LLM, MCP, agent runs, log scan for both profiles |

## Pinned artifacts

| Artifact | Reference |
|---|---|
| Operator | `ml-platform/splunk-ai-operator@sha256:a459c18de7c72c7115188ca4ef1bf9b3ff48b7cf4383b047d416c2b3488fcd9c` (tag `202612020958-281b7eb32769`, `ai-agent-runtime` 281b7eb). First build: `816375cb…` (30fbdd0) |
| AgentRuntime base | `ml-platform/agent-runtime@sha256:2784d621916db2381e570f28380d57964a2711ddd45d028b188785a7f85ee01e` (tag `202612021050-22c5235f28a8`, MPR-188 candidate revision 6). First build: `dcb9dc89…` (ai/ai-agent-runtime `main` 999ce8f) |
| Schema setup | `ml-platform/agent-runtime-schema-setup@sha256:13d4feaa22f0ca70cff9ce50c5a33a36744c091b0288e7f233e78e5048c493e0` |
| Launchpad carrier | `ml-platform/agent-runtime-provider-mltk@sha256:5cb890c6e9e8de7dea2d8587aa942203896f094a4f8f4e61159ad5b5cb4164d4` (tag `202612021051-80a42569e0`, MPR-188 candidate revision 6). First build: `4fa61981…` (ML/mltk/mltk `es_runtime_agent_feature` 80a4256) |
| SLIM | `ml-platform/slim-api@sha256:773224fe91f6b08e362ecc0539165038a685588c957beb2f93750842f4919a6c` (slim-api `feature/es-agent-runtime-slim-base` 074b791) |
| llama.cpp server | `ml-platform/llama-cpp-server@sha256:6c74f112381fbee304b5745b2ee0893bacd1a3dfe8cbda66e68bffebe810f0c7` |
| Model | `ml-platform/mpr196-llm-model@sha256:56c1fa49e34f80f3fec57e46495dd9c11d4c9cfa45464937da14abf792742ed8` (Qwen3-4B-Q4_K_M.gguf, file sha256 `7485fe6f…`) |
| Checkpoint DB (fixture only) | `docker.io/library/postgres@sha256:2d5c77ae…`, already present on the nodes from the fullfeature-dev install |
| Splunk MCP Server | Splunk app 2.2.0, package sha256 `520970d7…` (external input, not mirrored) |

All `ml-platform/` images are in `658391232643.dkr.ecr.us-west-2.amazonaws.com`.

## Findings during the work

- The probes first searched `earliest_time -24h`. The fixture's events were ingested once, so after a day
  the count dropped to 0 and the agent run still "passed" with a correct answer of 0. The probes now search
  all time, and the agent-run verdict requires the Splunk tool result itself to show count 5.
- `splunk-setup.sh` was not idempotent for data: each run added 5 events. Fixed; see Runs.
- Qwen3 needs thinking switched off in the chat template; `--reasoning-budget 0` leaves the reasoning in the answer.
- Product defects found, filed under MPR-281 for Kshitij: MPR-282 (`AGENT_LOADERS`), MPR-283 (SLIM `caCertRef`
  on upgrade), MPR-284 (terminating runtime logs a `networkPolicy` error), MPR-286 (cpuOnly Validate needs a
  HEC Secret). All four fixed in PR #304 and retested (Runs); the fixture's workarounds are removed.
- Seen during the retest, outside those four, filed as MPR-287 (evidence file, "Observations"): SLIM's AIService logs errors
  while it is deleted; "cannot persist runtime status" names API availability or permissions when the cause
  is a status write conflict; a normal schema-Job wait is logged as ERROR; AIPlatform `Ready` comes before SLIM
  serves.

## Exceptions

- `verify_ssl: false` for the Splunk MCP connection only: the in-cluster Splunk management certificate does
  not name the Service host. Accepted for this test fixture.
- The external BYO LLM for cpuOnly is the hosted model in another namespace of the same cluster.
