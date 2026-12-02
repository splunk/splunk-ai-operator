# AI Tier LLM and Splunk MCP test fixture (MPR-196)

Scripts that build, check and reset the fixture described in
[docs/agent-runtime/mpr-196-fixture.md](../../docs/agent-runtime/mpr-196-fixture.md).
Consumers start from [docs/agent-runtime/mpr-196-handoff.md](../../docs/agent-runtime/mpr-196-handoff.md).

| File | Purpose |
|---|---|
| `pins.env` | pinned images, model identity, endpoints and Secret names (no credential values) |
| `lib.sh` | shared helpers; `KUBECTL` selects the client (`sudo k0s kubectl` on a k0s controller) |
| `fullfeature/setup.sh` | applies the AgentRuntime `networkPolicy`, `AGENT_LOADERS` and SLIM `caCertRef` to the existing fullfeature platform; idempotent |
| `cpuonly/setup.sh [base\|llm\|platform\|pull-secret]` | builds the test-owned cpuOnly namespace: default-deny policies, checkpoint DB, internal CPU LLM, cpuOnly platform |
| `splunk/mcp-secrets.sh` | Splunk side: least-privilege MCP test identity and tokens (runs `splunk/splunk-setup.sh` in the Splunk pod), stored only in Secrets |
| `check.sh fullfeature\|cpuonly [--agent] [--out DIR]` | pass/fail health check; names each failed dependency as `FIXTURE BLOCKER` and exits 1 |
| `reset.sh cpuonly\|mcp-secrets` | removes only test-owned state |
| `model/push_model_image.py` | packages the verified model file as a reproducible single-layer OCI image and pushes it by digest |
| `probes/` | the LLM, Splunk MCP and full agent-run probes that `check.sh` runs inside the AgentRuntime pod |
