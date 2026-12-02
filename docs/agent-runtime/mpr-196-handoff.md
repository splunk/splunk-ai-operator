# MPR-196 fixture handoff for MPR-194 and MPR-198

What a Launchpad test needs to use the AI Tier LLM and Splunk MCP fixture. Details, network
boundary and reset: [mpr-196-fixture.md](mpr-196-fixture.md). This record contains no credential
value: every credential is a Kubernetes Secret reference.

## Who may reuse it

| Run | Fixture |
|---|---|
| fullfeature, on fullfeature-dev | the existing platform `fullfeature-dev-ai-platform` in `ai-platform`, hosted model `gpt_oss_20b` on the GPU worker |
| cpuOnly, on fullfeature-dev | platform `mpr261-cpuonly` in namespace `mpr261-cpuonly`, internal CPU model `qwen3-4b`; the hosted `gpt_oss_20b` as the external BYO endpoint |
| The six OS qualification runs (RHEL 9.8, RHEL 10.2, Ubuntu 24.04 × cpuOnly, fullfeature) | not directly: each runs on a pipeline host. They reuse the pinned inputs (model image, llama.cpp image, Splunk MCP app and identity setup, test request) and the scripts, with that host's endpoints in `pins.env` |

The fixture is shared and stateful. Run one Launchpad test at a time against it, and do not
change the fullfeature platform's `networkPolicy`, `AGENT_LOADERS` or `caCertRef`.

## Prerequisite check

From `tools/agent-runtime-fixture`, with cluster access (`KUBECTL="sudo k0s kubectl"` on the
fullfeature-dev controller):

```sh
./check.sh fullfeature            # add --agent for a full agent run (about 10 s)
./check.sh cpuonly                # add --agent for both full agent runs (about 20 s)
```

Expected health signal: exit code 0 and the last line `FIXTURE HEALTHY: <profile>`, after
21 (fullfeature) or 27 (cpuOnly) `PASS` lines with `--agent`. Anything else is a fixture problem, not a
product result: the script names each failed dependency as `FIXTURE BLOCKER: <check>` and exits 1.
Report it against MPR-196 instead of failing the product case. A `WARN` about the cpuOnly pull secret
means: run `cpuonly/setup.sh pull-secret` before a test that may pull images.

## Endpoints

All are cluster-internal Service names; the AgentRuntime reaches them under its MPR-205 NetworkPolicy.

| Purpose | fullfeature | cpuOnly |
|---|---|---|
| AgentRuntime run API (from inside the runtime pod) | `http://127.0.0.1:8080/system/ai-agent-runtime/v1/threads/<thread>/runs:json-stream` | same |
| AgentRuntime Service | `fullfeature-dev-ai-platform-agentruntime-mltk-svc.ai-platform:8080` | `mpr261-cpuonly-agentruntime-mltk-svc.mpr261-cpuonly:8080` |
| SLIM agent route | AIService `fullfeature-dev-ai-platform-slim`, condition `AgentRouteAvailable` | AIService `mpr261-cpuonly-slim`, condition `AgentRouteAvailable` |
| LLM | `http://fullfeature-dev-ai-platform-serve-svc.ai-platform.svc.cluster.local:8000/gpt_oss_20b/v1`, model `gpt_oss_20b` | internal: `http://cpu-llm.mpr261-cpuonly.svc.cluster.local:8080/v1`, model `qwen3-4b`; external BYO: the fullfeature URL above |
| Splunk MCP | `https://splunk-splunk-standalone-standalone-service.ai-platform.svc.cluster.local:8089/services/mcp` | same |

## Splunk MCP test identity

| Item | Value |
|---|---|
| Identity | Splunk user `mpr196-mcp`, role `mpr196_mcp_reader` (least privilege: search, `mcp_tool_execute`, own-token rights; index `mpr196_fixture` only) |
| Authentication | `Authorization: Bearer <token>`, an app-encrypted Splunk MCP token, valid until about 2026-12-30 (renew: `splunk/mcp-secrets.sh`) |
| Secret | `ai-platform/mpr196-splunk-mcp`: keys `url`, `token`, `username` |
| Negative identity | `ai-platform/mpr196-splunk-mcp-nomcp` (`token`, `username`): a valid token of a user without `mcp_tool_execute`; MCP returns 403 |
| Tool identifier | `splunk_run_query`. Also allow-listed in the test request: `splunk_get_user_info` |
| Expected data | `index=mpr196_fixture \| stats count` over all time (`earliest_time: "0"`) returns `count = 5`. Do not use a relative window: the events were ingested once, on 2026-11-30 |
| Expected refusals | another index (`_internal`) returns 0 rows; a write command (`outputlookup`) is refused with "insufficient privileges" |
| TLS | `verify_ssl: false`, an accepted exception for this fixture's Splunk MCP only (the Splunk management certificate does not name the Service host) |

Read the token from the Secret at test time and pass it only in the request body; never log the
request unmasked. The capture tool replaces it with `<MPR196_MCP_TOKEN>`.

## Reference request

[probes/agent_capture.py](../../tools/agent-runtime-fixture/probes/agent_capture.py) sends this from
inside the runtime pod, and `check.sh --agent` runs it:

```json
{
  "agentId": "agent-builder",
  "screenId": "mpr196-fixture",
  "tenant": {"name": "mpr196", "tier": "standard"},
  "content": "Use the splunk_run_query tool to run the search `index=mpr196_fixture | stats count` with earliest_time 0 (all time), then tell me the count in one sentence.",
  "custom": {
    "system_prompt": "You are a Splunk assistant. Use the provided tools to answer.",
    "llm": {"provider": "custom", "model": "<model>", "api_base": "<LLM endpoint>", "api_key": "unused",
            "response_variability": 0, "max_tokens": 2000, "reasoning_effort": "low"},
    "mcps": [{"name": "splunk", "type": "splunk", "tools": ["splunk_run_query", "splunk_get_user_info"],
              "connection_details": {"transport": "streamable_http", "url": "<Secret url>",
                                     "auth": {"type": "bearer", "token": "<Secret token>"},
                                     "verify_ssl": false, "timeout": 60}}]
  }
}
```

A healthy run streams three events and ends with `status: completed`, `error: null`, one
`tool_invocations` entry for `splunk_run_query` with `tool_call_status: success`, the Splunk result
`{"results":[{"count":"5"}],...}` in the tool message, and an answer that states 5. Recorded runs:
[validation/mpr-196-agent-runs.txt](validation/mpr-196-agent-runs.txt).

Model settings that matter:
- `gpt_oss_20b`: `max_tokens` about 2000 and `reasoning_effort: low`. With 256 tokens the reasoning uses
  the budget and the answer is empty.
- `qwen3-4b`: `max_tokens` 1024 is enough; leave out `reasoning_effort`. Thinking is off on the server.
  A run takes 12-30 s on CPU (about 1,400 prompt tokens at 65-79 tokens/s).

## Known product defects the fixture works around

| Defect | Effect on tests | Workaround in the fixture |
|---|---|---|
| MPR-282 | the operator sets only `AGENT_MODULE`; the runtime needs `AGENT_LOADERS` for SLIM's agentId `agent-builder` | `AGENT_LOADERS` set in the feature `env` on both platforms. Remove it when MPR-282 is fixed |
| MPR-283 | without `splunkConfiguration.caCertRef` the operator scales SLIM to 0 on a profiled platform | `caCertRef: splunk-issuer-ca` on both platforms |
| MPR-284 | a terminating AgentRuntime logs `networkPolicy: Required value` | none needed; ignore this log line during deletion tests |
| (to be filed) | cpuOnly with `splunkConfiguration.endpoint` + `secretRef` fails Validate for a missing HEC Secret | cpuOnly uses `trustedIssuers` |
