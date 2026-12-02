# AI Tier LLM and Splunk MCP test fixture (MPR-196)

A reusable, non-CI integration fixture. It gives the Launchpad tests (MPR-194, MPR-198 and
the qualification runs) a real model and a real Splunk MCP endpoint, reachable from where
ai-agent-runtime runs, without leaving the approved network boundary. It provides inputs only;
the consuming stories own their assertions and results. Consumers start from the
[handoff record](mpr-196-handoff.md). Evidence: [mpr-196-validation.md](mpr-196-validation.md).

Design source: the Agent-Runtime / AI-Tier Integration ERD (Confluence 1080352114691), §8.5
(what each product pod depends on), §14.4.1 (profiles), §14.4.2 (product route and trust) and
§14.4.4 (offline inventory).

Scripts: [tools/agent-runtime-fixture](../../tools/agent-runtime-fixture). Pinned inputs:
[pins.env](../../tools/agent-runtime-fixture/pins.env).

## Inventory

### Cluster

| Item | Value |
|---|---|
| Cluster | fullfeature-dev: shared k0s cluster, AWS account 658391232643, us-east-2 |
| Kubernetes | k0s v1.36.3, containerd 2.3.3, Calico CNI, Ubuntu 24.04.5 on every node; `ImageVolume` enabled (GA) |
| Nodes | `ip-10-0-39-38` controller (4 CPU, 15 GiB, control-plane taint); `ip-10-0-39-100` and `ip-10-0-39-102` CPU workers (16 CPU, 61 GiB, `splunk.ai/workload-type=cpu`); `ip-10-0-39-12` GPU worker (48 CPU, 499 GiB, 2 × NVIDIA RTX PRO 6000 Blackwell, `splunk.ai/workload-type=gpu`, taint `nvidia.com/gpu`) |
| Operator | `ml-platform/splunk-ai-operator:202612020958-281b7eb32769` (`sha256:a459c18d…`), built from `ai-agent-runtime` at 281b7eb (includes the MPR-282, 283, 284 and 286 fixes). The fixture needs this operator or later: it no longer sets `AGENT_LOADERS` and cpuOnly uses `endpoint` without a HEC Secret |
| AI Tier images | all digest-pinned in `658391232643.dkr.ecr.us-west-2.amazonaws.com/ml-platform/`; see [Pinned artifacts](mpr-196-validation.md#pinned-artifacts) |

### Profiles

| | fullfeature | cpuOnly |
|---|---|---|
| Namespace | `ai-platform` (shared; the existing platform) | `mpr261-cpuonly` (test-owned, label `mpr196-fixture`) |
| AIPlatform | `fullfeature-dev-ai-platform`, `spec.profile: fullfeature` | `mpr261-cpuonly`, `spec.profile: cpuOnly` |
| Features | saia, slim, agentruntime (`mltk`, runtime v2.0.0) | slim, agentruntime (`mltk`, runtime v2.0.0) |
| AgentRuntime placement | CPU workers | CPU workers; no Ray, Weaviate or vector DB; no GPU anywhere in the namespace |
| Checkpoint DB | `fullfeature-postgres` in `ai-platform` (existing) | `checkpoint-db` in `mpr261-cpuonly` (throwaway, emptyDir) |
| Model | hosted `gpt_oss_20b` on Ray Serve, GPU worker `ip-10-0-39-12` | internal `qwen3-4b` on llama.cpp, CPU worker `ip-10-0-39-100`; also the hosted `gpt_oss_20b` as the external BYO endpoint |

### Models

| Model | Identity | Artifact | Endpoint (from the runtime) |
|---|---|---|---|
| Hosted (fullfeature; external BYO for cpuOnly) | `gpt_oss_20b`, Ray Serve application `GptOss20b` | supplied by the fullfeature install (model artifacts in the cluster's object store) | `http://fullfeature-dev-ai-platform-serve-svc.ai-platform.svc.cluster.local:8000/gpt_oss_20b/v1` (also `…-head-svc…`); OpenAI-compatible, no `/v1/models` route |
| Internal CPU (cpuOnly) | `qwen3-4b`: Qwen/Qwen3-4B-GGUF `Qwen3-4B-Q4_K_M.gguf`, Apache-2.0, Hugging Face revision `bc640142c66e1fdd12af0bd68f40445458f3869b`, file sha256 `7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5` (2,497,280,256 bytes) | image `ml-platform/mpr196-llm-model@sha256:56c1fa49e34f80f3fec57e46495dd9c11d4c9cfa45464937da14abf792742ed8` (tag `qwen3-4b-q4_k_m-bc640142`): the file alone on a scratch base, mounted read-only as an image volume | `http://cpu-llm.mpr261-cpuonly.svc.cluster.local:8080/v1` |

The internal model runs on llama.cpp `ml-platform/llama-cpp-server@sha256:6c74f112381fbee304b5745b2ee0893bacd1a3dfe8cbda66e68bffebe810f0c7`
(build 12855, commit 9a278b02b; the same manifest as `ghcr.io/ggml-org/llama.cpp@sha256:6c74f112…`)
with 6 threads, a 16k context and `--chat-template-kwargs '{"enable_thinking":false}'`.
Qwen3 must have thinking switched off in the chat template: `--reasoning-budget 0` does not stop it, and
the reasoning then fills the answer (one test: 500 tokens of reasoning, a stray `</think>`, 74 s).
On these workers it evaluates prompts at about 65-79 tokens/s and generates about 12 tokens/s.
Qwen2.5-3B was not used: its licence is not Apache-2.0.

### Splunk MCP

The Splunk MCP Server is a Splunk app, an external input like AITK (ERD §10.6, §14.4.4). It is not part
of the AI Tier image inventory and is not mirrored. The Splunk side is set up once and left as it is.

| Item | Value |
|---|---|
| App | Splunk MCP Server 2.2.0 (`Splunk_MCP_Server`, package `splunk-mcp-server_220.tgz`, sha256 `520970d7454a84df86dcc90ede1a7eef6fe815001aa561efb8aa63d9d1027888`) on the in-cluster Splunk 10.2.9 (`splunk-splunk-standalone-standalone-0`, `etc/apps` on its PVC) |
| Endpoint | `https://splunk-splunk-standalone-standalone-service.ai-platform.svc.cluster.local:8089/services/mcp`, JSON-RPC over POST (streamable HTTP), MCP protocol 2025-11-25 |
| Authentication | `Authorization: Bearer <token>`. The token is an app-encrypted MCP token (`POST /services/mcp_token/tokens`, 30-day expiry; key pair 2048-bit). Splunk token authentication is enabled |
| Test identity | user `mpr196-mcp`, role `mpr196_mcp_reader`: `search`, `mcp_tool_execute`, `mcp_edit_tokens_own`, `edit_tokens_own`, `rest_properties_get`; searches only index `mpr196_fixture` (5 synthetic events, sourcetype `mpr196:probe`). Never `mcp_tool_admin` |
| Negative identity | user `mpr196-nomcp`, role `mpr196_no_mcp` (`search`, `edit_tokens_own`, no `mcp_tool_execute`) |
| Tool used by the tests | `splunk_run_query` (also allow-listed: `splunk_get_user_info`); the server offers 28 tools |
| Secrets (`ai-platform`) | `mpr196-splunk-mcp` (`url`, `token`, `username`), `mpr196-splunk-mcp-nomcp` (`token`, `username`), `mpr196-splunk-mcp-identity` (passwords; used only to mint tokens) |
| Setup | [splunk/splunk-setup.sh](../../tools/agent-runtime-fixture/splunk/splunk-setup.sh) run by [splunk/mcp-secrets.sh](../../tools/agent-runtime-fixture/splunk/mcp-secrets.sh), after the app is installed |

The current tokens were minted on 2026-12-02 and expire about 2027-01-01. To renew them, rerun `splunk/mcp-secrets.sh`: it updates the roles and users, keeps the existing MCP encryption key (HTTP 409 `key_exists` is expected), mints new tokens and rewrites the three Secrets. It ingests the 5 fixture events only into an empty index, so the count stays 5. Pods read the token per request, so nothing restarts. Earlier tokens are not revoked and stay valid until they expire; revoke them in Splunk if needed.

### Secret references

No fixture file or manifest contains a credential value. Every credential is a Secret reference:

| Secret | Namespace | Used by |
|---|---|---|
| `ecr-registry-secret` | `ai-platform` (refreshed every 4 h by the cluster's `fullfeature-ecr-refresh` timer); copied into `mpr261-cpuonly` by `cpuonly/setup.sh` | image pulls |
| `fullfeature-postgres` | `ai-platform` | fullfeature checkpoint DB (existing) |
| `mltk-postgres-conn` | `mpr261-cpuonly` | cpuOnly checkpoint DB; password generated at setup, never printed |
| `splunk-issuer-ca` (`ca.crt`) | both namespaces | SLIM's trust in the Splunk JWT issuer: the in-cluster Splunk CA bundle (`/opt/splunk/etc/auth/cacert.pem`) |
| `mpr196-splunk-mcp`, `mpr196-splunk-mcp-nomcp`, `mpr196-splunk-mcp-identity` | `ai-platform` | Splunk MCP connection data, read by the tests and passed per request |

## Network boundary

The cluster's nodes have public egress (they are AWS instances with a NAT path). The fixture does not
rely on that: the boundary is enforced for the fixture's pods by NetworkPolicy, and images come from the
private registry by digest.

- **AgentRuntime (both profiles).** The operator's MPR-205 policy `<svc>-network` allows ingress only
  from SLIM (8080) and, under fullfeature, Prometheus (9090). Egress only to DNS, the checkpoint DB and
  the declared peers:

  | Peer | Port | fullfeature | cpuOnly |
  |---|---|---|---|
  | kube-dns (`kube-system`, `k8s-app=kube-dns`, 10.96.0.10) | 53 UDP/TCP | yes | yes |
  | checkpoint DB | 5432 | `fullfeature-postgres` | `checkpoint-db` |
  | Ray head (`managedRay`), hosted model | 8000 | yes | through `runtimeEgress` to `ray.io/serve=true` pods |
  | internal LLM `cpu-llm` | 8080 | no | yes |
  | Splunk management (MCP) | 8089 | yes | yes |

- **cpuOnly namespace.** `fixture-default-deny` (all pods, ingress and egress) plus allow rules:
  DNS for all pods; `cpu-llm` ingress only from AgentRuntime pods; `checkpoint-db` ingress only from
  AgentRuntime pods; SLIM ingress only from the in-cluster Splunk pod, where AITK runs (8080, the
  AITK → SLIM product route); SLIM egress only to the AgentRuntime (8080) and Splunk (8089).
- **Observed** (see the validation record): from the AgentRuntime pods, `pypi.org`, `huggingface.co`
  and 1.1.1.1 are unreachable; the same holds for the cpuOnly SLIM and LLM pods. The cpuOnly AgentRuntime
  reaches only its four peers; the fullfeature PostgreSQL, the Ray dashboard (8265) and Splunk Web (8000)
  are blocked.
- **DNS.** Every endpoint is a cluster Service name under `cluster.local`, resolved by kube-dns.
- **TLS.** The LLM endpoints are in-cluster HTTP. The Splunk MCP endpoint is HTTPS on 8089 with
  Splunk's default management certificate, signed by the in-cluster Splunk CA, whose names do not include
  the Service host name.
  **Accepted test-fixture exception:** the tests send `verify_ssl: false` in the MCP connection details.
  It applies only to Splunk MCP on this fixture. A production MCP endpoint needs a certificate that names
  its host.

`check.sh` also checks the product route's network path: an HTTP request from the Splunk pod (AITK) to SLIM's
Service must get a response (a bare GET gets HTTP 400). `AgentRouteAvailable` alone reports readiness, not
reachability. For public egress, only a transport failure counts as blocked; an HTTP response of any
status, error statuses included, counts as reachable.

A missing or failing dependency is reported by `check.sh` as `FIXTURE BLOCKER: <check>` with a nonzero exit.

## Runbook

Run on a machine with `kubectl` access to the cluster (on the fullfeature-dev controller:
`export KUBECTL="sudo k0s kubectl"`), from `tools/agent-runtime-fixture`. Needs bash 4+, `jq`,
`openssl` and `base64`. Nothing is downloaded from the internet; every image is pulled by digest from
the private registry.

Prerequisites, external to the fixture: the AI Tier fullfeature install (operator, KubeRay, the hosted
models, the in-cluster Splunk) and the Splunk MCP Server app installed on that Splunk.

```sh
cd tools/agent-runtime-fixture
export KUBECTL="sudo k0s kubectl"

# Splunk side (once; again to renew the 30-day tokens)
splunk/mcp-secrets.sh

# fullfeature: AgentRuntime networkPolicy and SLIM caCertRef on the existing platform
fullfeature/setup.sh
./check.sh fullfeature --agent --out /tmp/mpr196-ff

# cpuOnly: namespace, policies, checkpoint DB, internal LLM, cpuOnly platform (about 3 minutes)
cpuonly/setup.sh
./check.sh cpuonly --agent --out /tmp/mpr196-cpu
```

`check.sh` exits 0 and ends with `FIXTURE HEALTHY: <profile>` when every check passes.
`cpuonly/setup.sh` takes the steps `base`, `llm`, `platform` and `pull-secret` separately. Run
`pull-secret` when `check.sh` warns that the copied pull secret is older than 12 hours: the pods keep
running, but a new pull would fail.

### Reset

`reset.sh` removes only test-owned state:

```sh
./reset.sh cpuonly        # the cpuOnly AIPlatform, then namespace mpr261-cpuonly
./reset.sh mcp-secrets    # the three MCP connection Secrets in ai-platform
```

It never touches the fullfeature AIPlatform or its workloads, Ray and the hosted models, SAIA, the
operator, the CRDs, the fullfeature PostgreSQL data, or the in-cluster Splunk and its apps, users,
roles and index. The settings `fullfeature/setup.sh` adds to the fullfeature platform are left in place:
the operator requires the `networkPolicy`, and an explicitly profiled SLIM route requires `caCertRef`.

To remove the Splunk-side test data as well, delete with a Splunk administrator: the users
`mpr196-mcp` and `mpr196-nomcp`, the roles `mpr196_mcp_reader` and `mpr196_no_mcp`, their MCP tokens and
the index `mpr196_fixture`. The MCP app itself is shared and stays.

### Rebuilding the model image

The model image was built once from the verified file and pushed by digest with
[model/push_model_image.py](../../tools/agent-runtime-fixture/model/push_model_image.py) (Python standard
library only; no container engine needed). It checks the file against `MODEL_SHA256`, writes a
reproducible single-layer tar (the file alone, fixed owner, mode and mtime; the same file always gives the
same digest), and pushes it with OCI labels for the source repository, revision, file sha256 and licence.
The registry password is read from stdin and kept in memory only:

```sh
aws ecr get-login-password --region us-west-2 | python3 model/push_model_image.py \
  --file Qwen3-4B-Q4_K_M.gguf --sha256 "$MODEL_SHA256" \
  --registry 658391232643.dkr.ecr.us-west-2.amazonaws.com --repository ml-platform/mpr196-llm-model \
  --tag qwen3-4b-q4_k_m-bc640142 --label org.opencontainers.image.licenses=Apache-2.0 ...
```

The image is equivalent to `FROM scratch` + `COPY Qwen3-4B-Q4_K_M.gguf /`. Record a new digest in `pins.env`.
The ECR repositories `ml-platform/llama-cpp-server` and `ml-platform/mpr196-llm-model` use immutable tags.

## Known limits and related defects

- Product defects found while building the fixture, all fixed in `ai-agent-runtime` 281b7eb (PR #304) and
  retested here: MPR-282 (the operator now renders `AGENT_LOADERS`; the fixture no longer sets it),
  MPR-283 (the upgrade preflight refuses a profiled platform without `splunkConfiguration.caCertRef`;
  the fixture keeps `caCertRef`, which the route requires), MPR-284 (no `networkPolicy` error when a
  feature is removed) and MPR-286 (cpuOnly validates with `endpoint` and no HEC Secret; the fixture now
  uses `endpoint` instead of `trustedIssuers`). See the validation record.
- The hosted `gpt_oss_20b` needs `max_tokens` of about 2000 and `reasoning_effort: low`; with 256 its
  reasoning uses the budget and the answer is empty.
- The external BYO LLM for cpuOnly is the hosted model in another namespace of the same cluster, not a
  service outside the cluster.
- The fixture's checkpoint database image is the PostgreSQL digest the fullfeature-dev install imported;
  in the ERD the checkpoint database is customer-managed.
