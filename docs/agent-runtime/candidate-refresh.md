# Agent Runtime candidate refresh procedure

MPR-188 tracks the integration candidates used by Agent Launchpad. The set contains four container images: Agent Runtime base, Launchpad carrier/provider, schema setup, and SLIM. The MLTK provider is delivered by the Launchpad carrier image. AITK is a Splunk app, not a container image, and its app/build and endpoint contract are recorded separately.

Revision 6 of [`config/agent-runtime/candidate-manifest.yaml`](../../config/agent-runtime/candidate-manifest.yaml) uses the supplied Runtime and MLTK fixture digests in the `image` references. `sourceTag` records each build tag. The MPR-188 review excluded independent registry digest verification, image provenance, owners, and architectures. The manifest history retains earlier references and acceptance evidence.

For MLTK, record `loaderSelection.environmentVariable: AGENT_LOADERS` and set
`loaderSelection.value` to the JSON string mapping both `agent-builder` and
`mltk` to the carrier's `agentModule`. The validator accepts the historical
`AGENT_MODULE` representation in previously saved candidate records. Both
representations render the loader map for MLTK.

Schema setup uses `/schema.sql` from `ai/ai-agent-runtime` commit `5a91e680`, applied with the PostgreSQL client tools. The checkpoint Secret is `mltk-postgres-conn`, type `Opaque`, with `DATABASE_URL`, `PG_HOST`, `PG_PORT`, `PG_USER`, `PG_PASSWORD`, and `PG_DBNAME`; both Runtime and schema setup consume it through `checkpointDbSecretRef`. The matching example is in [`config/samples/ai_v1_aiplatform_agentruntime.yaml`](../../config/samples/ai_v1_aiplatform_agentruntime.yaml).

Runtime's prefix is `/system/ai-agent-runtime/v1`. AITK uses `/tenant/slim-api/v1alpha1/agent/agent_runtime` on SLIM; its source is `ML/mltk/mltk`, branch `pmitra/aitk_app_runtime`. Its package version is `6.2.0`; packaging generates the build number and writes `githash`. The PostgreSQL URL and supplied fields work directly, with no additional TLS mode or certificate configuration.

## Refresh steps

1. Record the candidate image references and their service/config contracts. For AITK, record the Splunk app version/build and its endpoint/config contract. Image provenance, owners, architectures, and current registry digest verification are outside this story's reviewed scope.
2. Save the preceding manifest before editing. Record new values in the next manifest revision and append a history item with date, source of the confirmed contract, changed fields, and reason. For every changed image, retain its old reference under that history item's `previousImages.<component>` key. When supplied with an immutable digest and a build tag, record `<repository>@sha256:<digest>` in `image` and the build tag in `sourceTag`. The renderer and snapshot inventory use the `image` field. Clear stale digest metadata or retain it explicitly as historical evidence. Keep unresolved required fields marked pending so the validator can flag them before rendering.
3. Compare ports, service routes, required environment and Secret keys, TLS/auth mode, endpoint paths, and the schema migration entry point with the existing contract. Startup, liveness, and readiness probes use the shared `GET /health` API on Runtime and SLIM. Retain database checks during schema setup and Runtime startup; periodic PostgreSQL connectivity checks are not required. Record the contract revision and flag missing required details.
4. Re-render the operator configuration against the updated candidate record and run the focused local contract/render checks. Confirm SLIM receives both `PLATFORM_URL` and `AI_TIER_AGENT_RUNTIME_URL`; `PLATFORM_URL` propagates the resolved `AIService.spec.aiPlatformUrl` through the existing normalization. A currently empty CPU-only input is a system observation, not a constraint; a supplied URL must be preserved under either profile. The story owner confirms the selected SLIM image accepts `AI_TIER_AGENT_RUNTIME_URL`; the previously inspected SLIM commit does not define this candidate's contract.
5. Record the validation command/scope, outcome, and any defect or build reference next to the new history entry. A passing local render/contract check establishes compatibility evidence only; it does not qualify the candidate for product release.

Final immutable release selection and certification remain in MPR-216. Image mirroring and execution are covered by the image snapshot tool: see [image-snapshot.md](image-snapshot.md) for how a candidate revision is resolved to digests, mirrored, verified and refreshed.

## Local validation and rendering

Run from the repository root:

```sh
go run ./cmd/candidate-contract --profile cpuOnly > /tmp/mpr188-cpuOnly.yaml
go run ./cmd/candidate-contract --profile fullfeature > /tmp/mpr188-fullfeature.yaml
```

The command validates the record against the supported contract and selected compatibility pair, projects its images/module into the operator's existing `RELATED_IMAGE_*` / `RELATED_AGENT_RUNTIME_MODULE_PROVIDER_*` inputs, and runs the real Runtime/SLIM reconcilers against an in-memory client. The result includes the candidate revision, operator environment, API prefix, AITK dependency, and rendered Deployments/Services/schema Job. It validates all four images, service routing/selectors, ports, shared health probes, loader selection, Secret references, and both SLIM variables. `platform-url-origin` and `agentruntime-service-origin` in the candidate bindings identify those derivations. The rendered `PLATFORM_URL` is compared with the resolved input URL, independently of profile; the snapshot records that input as `platformUrlInput`.

The schema Job's completion is simulated to exercise the dependent render stages. Synthetic Secret values stay inside the fixture and are excluded from output. The tool loads no kubeconfig and contacts no cluster, registry, PostgreSQL server, or product endpoint.

Validate a candidate refresh using the saved preceding record:

```sh
go run ./cmd/candidate-contract \
  --manifest config/agent-runtime/testdata/candidate-refresh.yaml \
  --previous config/agent-runtime/candidate-manifest.yaml \
  --profile cpuOnly > /tmp/mpr188-refreshed.yaml
```

The checked-in synthetic revision 7 fixture changes only SLIM's tag for local rendering and records revision 6's SLIM tag in its refresh history. Repeat with `--profile fullfeature` for the other profile. For an actual refresh, use the updated record with the preceding snapshot in `--previous`. Changing a base or carrier may require a new pending matrix pair. The matrix's documentation-only policy reports absent pairs as `unlisted`. A blocked or mismatched selected pair fails validation.

Run the focused regression checks:

```sh
go test ./internal/candidatecontract ./cmd/candidate-contract \
  ./pkg/ai/features/slim ./pkg/ai/features/agentruntime ./pkg/ai -count=1
go vet ./internal/candidatecontract ./cmd/candidate-contract \
  ./pkg/ai/features/slim ./pkg/ai/features/agentruntime
```

Append the outcome and report reference to the new history entry after validation. The original revision 5 and synthetic refresh results are recorded in [mpr-188-validation.md](mpr-188-validation.md) and its machine-readable evidence file. The current compatibility pair remains pending product qualification.

## Revision 6 validation

The local candidate refresh check passed from revision 5 to 6 and from revision
6 to the synthetic revision 7. Rendering and image inventory selected the
supplied Runtime and carrier digests for both `cpuOnly` and `fullfeature`.
The rendered Runtime Deployment included both MLTK loader IDs.
The candidate contract, image snapshot, air-gap bundle, and upgrade and
rollback preflight tests passed locally.

## Revision 8 CPU qualification candidate

Revision 8 selects SLIM build `aitier-rtx-feature-ae745d0e53d0` by digest.
It includes the merged correction that keeps Agent Builder structured output
inside Runtime's opaque `custom` block. The preceding SLIM image sent an extra
top-level `structuredOutput`, which Runtime rejected with HTTP 422 and AITK
reported as an internal server error. Other candidate images are unchanged.
The Linux/AMD64 image exists in both Oregon and the Ohio mirror; live CPU
qualification is recorded in ai-tier-automation's pipeline evidence.

## Revision 9 CPU MCP and reasoning

Revision 9 rebuilds the product wheel at MLTK commit `d1df2300c511` over the
previous carrier's unchanged dependency layers. Custom LLM's explicit `NONE`
reasoning setting reaches the OpenAI-compatible server as `none`; omission had
allowed Qwen to exhaust the response limit on reasoning without an answer.
The matching operator mounts the explicitly configured Splunk CA into Runtime
for verified MCP HTTPS. A supplied complete trust-bundle environment setting
continues to take precedence. The default configured bundle applies to all
Runtime HTTPS clients, matching SLIM's existing CA-reference behavior.
The new carrier is pinned by its immutable Ohio mirror digest. Product
qualification remains pending until the live CPU pipeline completes.
