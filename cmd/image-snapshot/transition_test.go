package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	jsonpatch "github.com/evanphx/json-patch/v5"
	"github.com/splunk/splunk-ai-operator/internal/candidatecontract"
	"github.com/splunk/splunk-ai-operator/internal/imagesnapshot"
	"github.com/splunk/splunk-ai-operator/internal/runtimetransition"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

type transitionRegistry struct {
	images map[string]string
	calls  []string
}

func (r *transitionRegistry) Describe(_ context.Context, ref string) (*imagesnapshot.Described, error) {
	r.calls = append(r.calls, ref)
	digest, ok := r.images[ref]
	if !ok {
		return nil, fmt.Errorf("image server echoed password=synthetic-registry-canary")
	}
	return &imagesnapshot.Described{Digest: digest, PlatformDigests: map[string]string{imagesnapshot.Platform: digest}}, nil
}

func (r *transitionRegistry) Copy(_ context.Context, _, _ string) error {
	panic("transition preflight must never copy an image")
}

func TestPreflightTransitionCommand(t *testing.T) {
	for _, profile := range imagesnapshot.Profiles {
		t.Run(profile, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, body string) string {
				t.Helper()
				path := dir + "/" + name
				require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
				return path
			}

			reg := &transitionRegistry{images: map[string]string{}}
			pin := func(repo, char string) string {
				digest := "sha256:" + strings.Repeat(char, 64)
				ref := "registry.example/" + repo + "@" + digest
				reg.images[ref] = digest
				return ref
			}
			baseImage := pin("runtime", "a")
			targetImage := pin("runtime", "b")
			carrier := pin("carrier", "c")
			schema := pin("schema", "d")
			slim := pin("slim", "e")
			var candidate candidatecontract.Manifest
			require.NoError(t, candidatecontract.Read("../../config/agent-runtime/candidate-manifest.yaml", &candidate))
			candidate.Spec.CompatibilityPair = "test-baseline"
			for component, ref := range map[string]string{
				"runtimeBase": baseImage, "launchpadCarrier": carrier, "schemaSetup": schema, "slim": slim,
			} {
				entry := candidate.Spec.Components[component]
				entry.Image = ref
				candidate.Spec.Components[component] = entry
			}
			baseYAML, err := yaml.Marshal(&candidate)
			require.NoError(t, err)
			baseline := write("baseline.yaml", string(baseYAML))
			candidate.Metadata.Name = "test-target"
			candidate.Spec.CompatibilityPair = "test-target"
			candidate.Spec.RuntimeVersion = "v2.1.0"
			entry := candidate.Spec.Components["runtimeBase"]
			entry.Image = targetImage
			candidate.Spec.Components["runtimeBase"] = entry
			targetYAML, err := yaml.Marshal(&candidate)
			require.NoError(t, err)
			target := write("target.yaml", string(targetYAML))
			operatorYAML := fmt.Sprintf(`apiVersion: apps/v1
kind: Deployment
metadata: {name: operator, namespace: operator}
spec:
  template:
    spec:
      containers:
      - name: manager
        env:
        - {name: RELATED_IMAGE_AGENT_RUNTIME_BASE_V2_0_0, value: "%s"}
        - {name: RELATED_IMAGE_AGENT_RUNTIME_BASE_V2_1_0, value: "%s"}
        - {name: RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK, value: "%s"}
        - {name: RELATED_IMAGE_AGENT_RUNTIME_SCHEMA_SETUP, value: "%s"}
        - {name: RELATED_IMAGE_SLIM_API, value: "%s"}
        - {name: RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK, value: "agentcore_operations.loader:MLTKAgentLoader"}
`, baseImage, targetImage, carrier, schema, slim)
			operator := write("manager.yaml", operatorYAML)

			approval := runtimetransition.Approval{
				RecordType: runtimetransition.ApprovalType, Version: 1, Evidence: "fixture approval",
				Profiles: []string{profile},
				Baseline: runtimetransition.CandidateApproval{
					CandidateSHA256: imagesnapshot.Checksum(baseYAML), BaseDigest: reg.images[baseImage],
				},
				Target: runtimetransition.CandidateApproval{
					CandidateSHA256: imagesnapshot.Checksum(targetYAML), BaseDigest: reg.images[targetImage], LogLevel: "warning",
				},
				CarrierDigest: reg.images[carrier], SchemaDigest: reg.images[schema], SLIMDigest: reg.images[slim],
			}
			approvalYAML, err := yaml.Marshal(approval)
			require.NoError(t, err)
			approvalPath := write("approval.yaml", string(approvalYAML))
			platform := func(version, level string) string {
				config := fmt.Sprintf(`apiVersion: ai.splunk.com/v1
kind: AIPlatform
metadata: {name: tier, namespace: tier, uid: current-uid, resourceVersion: "145"}
spec:
  profile: %s
  features:
  - name: agentruntime
    provider: mltk
    checkpointDbSecretRef: existing-db
    runtimeVersion: %s
    env:
      KEPT_SETTING: synthetic-value-that-must-not-be-output
  - name: slim
`, profile, version)
				if level != "" {
					config = strings.Replace(config, "    env:\n", "    env:\n      LOG_LEVEL: "+level+"\n", 1)
				}
				return config
			}
			basePlatform := platform("v2.0.0", "")
			targetPlatform := platform("v2.1.0", "warning")
			from := write("from.yaml", basePlatform)
			to := write("to.yaml", targetPlatform)
			invoke := func(direction, from, to, operator string, flags ...string) (int, string, string) {
				t.Helper()
				var out, errOut bytes.Buffer
				args := []string{"preflight-transition", "--approval", approvalPath, "--baseline-candidate", baseline,
					"--target-candidate", target, "--matrix", "../../config/agent-runtime/compatibility-matrix.yaml",
					"--operator", operator, "--from", from, "--to", to, "--direction", direction}
				exit := run(append(args, flags...), &out, &errOut, func(bool) imagesnapshot.Registry { return reg })
				return exit, out.String(), errOut.String()
			}

			for _, direction := range []string{runtimetransition.Upgrade, runtimetransition.Rollback} {
				t.Run(direction, func(t *testing.T) {
					inputFrom, inputTo := from, to
					start, end := basePlatform, targetPlatform
					if direction == runtimetransition.Rollback {
						inputFrom, inputTo = to, from
						start, end = end, start
					}
					reg.calls = nil
					exit, out, report := invoke(direction, inputFrom, inputTo, operator)
					require.Zero(t, exit, report)
					require.Len(t, reg.calls, 5)
					require.NotContains(t, out+report, "synthetic-value-that-must-not-be-output")
					var decision runtimetransition.Decision
					require.NoError(t, json.Unmarshal([]byte(report), &decision))
					require.Equal(t, direction, decision.Direction)
					require.Equal(t, profile, decision.Profile)
					require.Equal(t, schema, decision.VerifiedImages["schema"])
					evidence, err := json.Marshal(decision)
					require.NoError(t, err)
					t.Logf("transitionPreflight=%s", evidence)

					patch, err := jsonpatch.DecodePatch([]byte(out))
					require.NoError(t, err)
					startJSON, err := yaml.YAMLToJSON([]byte(start))
					require.NoError(t, err)
					endJSON, err := yaml.YAMLToJSON([]byte(end))
					require.NoError(t, err)
					got, err := patch.Apply(startJSON)
					require.NoError(t, err)
					require.JSONEq(t, string(endJSON), string(got))
					_, err = patch.Apply(bytes.Replace(startJSON, []byte(`"145"`), []byte(`"146"`), 1))
					require.Error(t, err, "a concurrent edit must invalidate the patch")
					_, err = patch.Apply(bytes.Replace(startJSON, []byte("current-uid"), []byte("other-uid"), 1))
					require.Error(t, err, "another platform object must invalidate the patch")
				})
			}

			t.Run("stage only a new target alias", func(t *testing.T) {
				currentYAML := strings.ReplaceAll(operatorYAML, fmt.Sprintf("        - {name: RELATED_IMAGE_AGENT_RUNTIME_BASE_V2_1_0, value: %q}\n", targetImage), "")
				currentPath := write("current-operator.yaml", currentYAML)
				exit, out, report := invoke(runtimetransition.Upgrade, from, to, operator, "--current-operator", currentPath)
				require.Zero(t, exit, report)
				require.Empty(t, out, "staging approval must not emit a platform patch")

				previousSchema := strings.Replace(currentYAML, "/schema@", "/older-schema-mirror@", 1)
				currentPath = write("unexpected-staging.yaml", previousSchema)
				exit, out, report = invoke(runtimetransition.Upgrade, from, to, operator, "--current-operator", currentPath)
				require.Equal(t, 1, exit)
				require.Empty(t, out)
				require.Contains(t, report, "staging may only add the new target base mapping")
			})

			t.Run("reject before issuing patch", func(t *testing.T) {
				testCases := []struct{ name, targetPath, operatorPath, want string }{
					{"checkpoint change", write("bad-db.yaml", strings.ReplaceAll(targetPlatform, "existing-db", "different-db")), operator, "only the approved"},
					{"profile change", write("bad-profile.yaml", strings.ReplaceAll(targetPlatform, "profile: "+profile, "profile: unsupported")), operator, "only the approved"},
					{"unapproved setting", write("bad-env.yaml", strings.ReplaceAll(targetPlatform, "LOG_LEVEL: warning", "LOG_LEVEL: error")), operator, "LOG_LEVEL"},
					{"schema digest change", to, write("bad-schema.yaml", strings.ReplaceAll(operatorYAML, schema, carrier)), "staged schema image"},
					{"unresolved tag", to, write("tag.yaml", strings.ReplaceAll(operatorYAML, targetImage, "registry.example/runtime:moving")), "immutable reference"},
				}
				for _, tc := range testCases {
					t.Run(tc.name, func(t *testing.T) {
						exit, out, report := invoke(runtimetransition.Upgrade, from, tc.targetPath, tc.operatorPath)
						require.Equal(t, 1, exit)
						require.Empty(t, out)
						require.Contains(t, report, tc.want)
					})
				}
				delete(reg.images, targetImage)
				exit, out, report := invoke(runtimetransition.Upgrade, from, to, operator)
				require.Equal(t, 1, exit)
				require.Empty(t, out)
				require.Contains(t, report, "could not resolve the staged target image")
				require.NotContains(t, report, "synthetic-registry-canary")
			})
		})
	}
}
