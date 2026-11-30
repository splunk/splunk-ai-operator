# AgentRuntime base image upgrade and rollback

The supported transition changes one AIPlatform-managed AgentRuntime's versioned
base image and, optionally, its `LOG_LEVEL`. The same carrier, loader, schema
setup image, SLIM image, AITK contract and checkpoint Secret are used in both
directions. The platform, profile, provider key, sibling features, network
policy, TLS configuration and schema retry nonce stay fixed. Existing
Kubernetes Service identity and the customer-managed PostgreSQL database are
retained. Runtime and route readiness may be false while the Deployment rolls.

The shared schema digest and unchanged schema inputs let both directions reuse
the same schema success, including after Job TTL cleanup. A new schema digest
needs independent approval covering database effects and old/new Runtime
compatibility. The procedure below has a fixed schema and performs no SQL
downgrade. Coordinate checkpoint Secret changes and other operator or platform
configuration changes outside the transition window.

## Approve and stage the image mappings

Use the [candidate contract](candidate-contract-review.md) and a reviewed
transition approval for the exact compatible baseline and target. Record both
candidate file SHA-256 checksums and both base-image manifest digests. Also
record the common carrier, schema setup and SLIM manifest digests, the allowed
profiles and the evidence authorizing that pairing. The approval is a reviewed
deployment input. A candidate listed as pending in the compatibility matrix
does not itself supply transition approval.

An approval file has the following shape. The three common digests must apply
to both candidates. Omit `logLevel` to retain the image default, or specify
`info`, `warning` or `error`. Treat development approvals as applicable only to
their stated fixtures and profiles.

```yaml
recordType: agent-runtime-transition-approval
version: 1
evidence: <reference to the reviewed pairing and schema compatibility>
profiles: [cpuOnly]
baseline:
  candidateSHA256: <baseline candidate file sha256 in hex>
  baseDigest: sha256:<baseline linux/amd64 manifest>
target:
  candidateSHA256: <target candidate file sha256 in hex>
  baseDigest: sha256:<target linux/amd64 manifest>
  logLevel: warning
carrierDigest: sha256:<common carrier manifest>
schemaDigest: sha256:<common schema setup manifest>
slimDigest: sha256:<common SLIM manifest>
```

Use the [image snapshot process](image-snapshot.md) to resolve candidate tags
and prepare immutable mirror references. Obtain registry access using the
existing Docker credential configuration. For an air-gapped installation, use
the configured private mirror references. The transition preflight queries the
registry named by each pinned reference and performs no copy or fallback.

Stage both digests as literal `repo@sha256:…` versioned mappings in
`images.agentRuntime.baseImages` for the installer or
`agentRuntimeBaseImages` for Helm. The version keys must be distinct after
normalizing to operator environment names. Keep all existing mappings for
active consumers. Keep the common images pinned in their existing installer or
chart values.

If the target mapping must be staged on a live operator, derive the proposed
Deployment from its live configuration. Review the diff and confirm that the
sole spec change is adding the new target base alias. Retain every existing
mapping, including the default base, carrier, schema, and SLIM. Use the
**rendered** proposed Deployment as `--operator` and the live export as
`--current-operator` when preflighting the addition. Apply the operator alias
through the existing installation mechanism after the check succeeds. This
staging check emits a decision without a platform patch. Wait for
the operator Deployment to converge and rerun preflight with its actual live
export as `--operator` before applying the generated AIPlatform patch.

## Apply the preflighted change

1. Export the current AIPlatform and operator Deployment from the intended
   cluster. Copy the AIPlatform export to a proposed input. Change only the
   approved AgentRuntime's `spec.features[].runtimeVersion` and, if approved,
   `spec.features[].env.LOG_LEVEL`. Keep the identity and the explicit
   checkpoint Secret reference. Use private scratch files for the exports.
2. Run the preflight and apply its output only on success. The emitted JSON
   Patch tests the current AIPlatform UID and resource version and changes only the
   approved fields. If the resource version has changed, re-export the current
   platform and rerun preflight. Keep the redacted decision report with the
   rollout evidence.

```sh
image-snapshot preflight-transition --direction upgrade \
  --approval "$approval" --baseline-candidate "$baseline_candidate" \
  --target-candidate "$target_candidate" --matrix "$matrix" \
  --operator "$operator_export" --from "$current_platform" --to "$proposed_platform" \
  --report "$decision_report" > "$patch_file" &&
kubectl -n "$namespace" patch aiplatform "$platform" --type=json --patch-file "$patch_file"
```

3. Observe the generated AIService and Deployment. Check that the observed
   generation is current, `PostgresSchemaSetupReady`, `AgentRuntimeDeploymentReady`,
   `AgentRuntimeServiceReady`, `AgentRuntimeEndpointReady` and overall `Ready` are true, and the ready endpoint targets the new Runtime
   image. Check the actual Pod image digest and confirm the Service UID and
   ClusterIP, checkpoint Secret reference and database identity are retained.
   Capture a redacted before/after managed-resource snapshot and condition
   timeline. A `RolloutDeadlineExceeded` reason means inspect the Deployment
   and Pod events for image pull or readiness failure, then use the rollback
   procedure as needed.

To roll back, export the **current** AIPlatform, including a failed target, and
propose the approved baseline `runtimeVersion` and log setting. Rerun the same
command with `--direction rollback` and a new decision report path. Observe
the baseline Deployment and ready endpoint before declaring recovery. Restore
the same configuration in the system that manages the AIPlatform so later
installs apply the intended version. Editing the generated Deployment or
calling `kubectl rollout undo` is overwritten by reconciliation.

The [MPR-204 evidence](validation/mpr-204-live-results.json) records the proposed
baseline Runtime, carrier and schema digests. That run established checkpoint
wiring through pod replacement. It supplies baseline evidence for this
procedure.

On 27 November 2026, the isolated `agentruntime-dev` smoke switched from that
baseline to ECR build `202609171813-23bf6e41bd86` and restored the baseline.
The test verified the pinned image at each ready endpoint and retained the
Service identity, carrier, schema Job, checkpoint reference and synthetic SQL
marker. Both images were built from the same Runtime source. The target was a
test wrapper selected for this development fixture. [Live validation
record](validation/mpr-206-live-results.json)

See the [local validation record](validation/mpr-206-local-results.json) for
preflight decisions and before/after reconciliation snapshots from both profiles.
