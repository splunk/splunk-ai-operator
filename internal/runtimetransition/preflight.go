// Package runtimetransition validates the configuration for an in-place
// AgentRuntime base image transition before the platform is changed.
package runtimetransition

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/internal/candidatecontract"
	"github.com/splunk/splunk-ai-operator/internal/imagesnapshot"
	"github.com/splunk/splunk-ai-operator/pkg/ai/credentials"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

const (
	ApprovalType = "agent-runtime-transition-approval"
	Upgrade      = "upgrade"
	Rollback     = "rollback"
	logLevelKey  = "LOG_LEVEL"
)

type Approval struct {
	RecordType    string            `json:"recordType"`
	Version       int               `json:"version"`
	Evidence      string            `json:"evidence"`
	Profiles      []string          `json:"profiles"`
	Baseline      CandidateApproval `json:"baseline"`
	Target        CandidateApproval `json:"target"`
	CarrierDigest string            `json:"carrierDigest"`
	SchemaDigest  string            `json:"schemaDigest"`
	SLIMDigest    string            `json:"slimDigest"`
}

type CandidateApproval struct {
	CandidateSHA256 string `json:"candidateSHA256"`
	BaseDigest      string `json:"baseDigest"`
	LogLevel        string `json:"logLevel,omitempty"`
}

type Candidate struct {
	Manifest candidatecontract.Manifest
	Checksum string
}

type Inputs struct {
	Approval         Approval
	ApprovalChecksum string
	Baseline         Candidate
	Target           Candidate
	Matrix           candidatecontract.Matrix
	From             aiv1.AIPlatform
	To               aiv1.AIPlatform
	Operator         appsv1.Deployment
	CurrentOperator  *appsv1.Deployment
	Direction        string
}

type Decision struct {
	Direction       string            `json:"direction"`
	OperatorStaging bool              `json:"operatorStaging,omitempty"`
	Profile         string            `json:"profile"`
	Platform        string            `json:"platform"`
	Provider        string            `json:"provider"`
	ApprovalSHA256  string            `json:"approvalSHA256"`
	FromVersion     string            `json:"fromVersion"`
	FromCandidate   string            `json:"fromCandidateSHA256"`
	FromLogLevel    string            `json:"fromLogLevel,omitempty"`
	ToVersion       string            `json:"toVersion"`
	ToCandidate     string            `json:"toCandidateSHA256"`
	ToLogLevel      string            `json:"toLogLevel,omitempty"`
	VerifiedImages  map[string]string `json:"verifiedImages"`
}

type patchOperation struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value,omitempty"`
}

var (
	digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	sumPattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Check returns a patch only after both directions' image inputs and the
// requested configuration have passed preflight. The patch tests the exact
// platform version the decision was based on.
func Check(ctx context.Context, reg imagesnapshot.Registry, in Inputs) (*Decision, []byte, error) {
	if err := validateContract(in); err != nil {
		return nil, nil, err
	}
	baseline, target := &in.Baseline.Manifest, &in.Target.Manifest
	from, to := baseline, target
	fromApproval, toApproval := in.Approval.Baseline, in.Approval.Target
	switch in.Direction {
	case Upgrade:
	case Rollback:
		from, to = to, from
		fromApproval, toApproval = toApproval, fromApproval
	default:
		return nil, nil, fmt.Errorf("direction must be upgrade or rollback")
	}

	provider := baseline.Spec.Components["launchpadCarrier"].Provider
	index, err := validatePlatformChange(in.From, in.To, in.Approval.Profiles, provider, from, to, fromApproval, toApproval)
	if err != nil {
		return nil, nil, err
	}
	if in.CurrentOperator != nil {
		if in.Direction != Upgrade {
			return nil, nil, fmt.Errorf("operator image staging is only supported before upgrade")
		}
		if err := verifyStagingAddition(in.CurrentOperator, &in.Operator, baseVersionKey(target)); err != nil {
			return nil, nil, err
		}
	}
	verified, err := verifyStagedImages(ctx, reg, &in.Operator, baseline, target, in.Approval)
	if err != nil {
		return nil, nil, err
	}

	decision := &Decision{
		Direction: in.Direction, OperatorStaging: in.CurrentOperator != nil, Profile: string(in.From.Spec.ResolvedProfile()),
		Platform: in.From.Namespace + "/" + in.From.Name, Provider: provider,
		ApprovalSHA256: in.ApprovalChecksum,
		FromVersion:    from.Spec.RuntimeVersion, FromCandidate: fromApproval.CandidateSHA256, FromLogLevel: fromApproval.LogLevel,
		ToVersion: to.Spec.RuntimeVersion, ToCandidate: toApproval.CandidateSHA256, ToLogLevel: toApproval.LogLevel,
		VerifiedImages: verified,
	}
	if in.CurrentOperator != nil {
		return decision, nil, nil
	}

	featurePath := fmt.Sprintf("/spec/features/%d", index)
	operations := []patchOperation{
		{Op: "test", Path: "/metadata/uid", Value: in.From.UID},
		{Op: "test", Path: "/metadata/resourceVersion", Value: in.From.ResourceVersion},
		{Op: "replace", Path: featurePath + "/runtimeVersion", Value: to.Spec.RuntimeVersion},
	}
	// Keep arbitrary environment settings out of the patch and evidence. The
	// only setting this transition may add or remove is the approved log level.
	envPath := featurePath + "/env"
	if fromApproval.LogLevel != toApproval.LogLevel {
		switch {
		case toApproval.LogLevel == "":
			operations = append(operations, patchOperation{Op: "remove", Path: envPath + "/" + logLevelKey})
		case len(in.From.Spec.Features[index].Env) == 0:
			operations = append(operations, patchOperation{Op: "add", Path: envPath, Value: map[string]string{logLevelKey: toApproval.LogLevel}})
		default:
			operations = append(operations, patchOperation{Op: "add", Path: envPath + "/" + logLevelKey, Value: toApproval.LogLevel})
		}
	}
	patch, err := json.MarshalIndent(operations, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("could not encode the preflighted platform patch")
	}
	return decision, patch, nil
}

func validateContract(in Inputs) error {
	approval := in.Approval
	if approval.RecordType != ApprovalType || approval.Version != 1 || strings.TrimSpace(approval.Evidence) == "" {
		return fmt.Errorf("a version 1 transition approval with an evidence reference is required")
	}
	for _, digest := range []string{approval.Baseline.BaseDigest, approval.Target.BaseDigest, approval.CarrierDigest, approval.SchemaDigest, approval.SLIMDigest} {
		if !digestPattern.MatchString(digest) {
			return fmt.Errorf("approval must record all image digests as sha256 manifest digests")
		}
	}
	if approval.Baseline.BaseDigest == approval.Target.BaseDigest {
		return fmt.Errorf("baseline and target must have distinct base-image digests")
	}
	for _, profile := range approval.Profiles {
		if profile != imagesnapshot.ProfileCPUOnly && profile != imagesnapshot.ProfileFullFeature {
			return fmt.Errorf("approval contains an unsupported profile")
		}
	}

	baseline, target := &in.Baseline.Manifest, &in.Target.Manifest
	for _, side := range []struct {
		name      string
		candidate Candidate
		approved  CandidateApproval
	}{
		{"baseline", in.Baseline, approval.Baseline},
		{"target", in.Target, approval.Target},
	} {
		if !sumPattern.MatchString(side.approved.CandidateSHA256) || side.candidate.Checksum != side.approved.CandidateSHA256 {
			return fmt.Errorf("%s candidate does not match the approved file checksum", side.name)
		}
		if err := side.candidate.Manifest.Validate(); err != nil {
			return fmt.Errorf("%s candidate: %w", side.name, err)
		}
		if _, err := side.candidate.Manifest.MatrixStatus(&in.Matrix); err != nil {
			return fmt.Errorf("%s candidate: %w", side.name, err)
		}
		for _, image := range []struct{ component, digest string }{
			{"runtimeBase", side.approved.BaseDigest},
			{"launchpadCarrier", approval.CarrierDigest},
			{"schemaSetup", approval.SchemaDigest},
			{"slim", approval.SLIMDigest},
		} {
			ref, err := imagesnapshot.ParseRef(side.candidate.Manifest.Spec.Components[image.component].Image)
			if err != nil || (ref.Digest != "" && ref.Digest != image.digest) {
				return fmt.Errorf("%s %s image conflicts with the approved digest", side.name, image.component)
			}
		}
		switch side.approved.LogLevel {
		case "", "info", "warning", "error":
		default:
			return fmt.Errorf("%s candidate has an unsupported LOG_LEVEL in the approval", side.name)
		}
	}

	if baseline.Spec.ContractVersion != target.Spec.ContractVersion || !reflect.DeepEqual(baseline.EffectiveContract(), target.EffectiveContract()) {
		return fmt.Errorf("transition must retain the runtime, schema and endpoint contract")
	}
	for _, name := range []string{"launchpadCarrier", "schemaSetup", "slim", "aitk"} {
		if !reflect.DeepEqual(baseline.Spec.Components[name], target.Spec.Components[name]) {
			return fmt.Errorf("transition must retain the %s candidate configuration", name)
		}
	}
	if baseVersionKey(baseline) == baseVersionKey(target) {
		return fmt.Errorf("baseline and target must use distinct operator runtime-version mappings")
	}
	return nil
}

func baseVersionKey(candidate *candidatecontract.Manifest) string {
	return candidateEnvKey(candidate, "RELATED_IMAGE_AGENT_RUNTIME_BASE_")
}

func candidateEnvKey(candidate *candidatecontract.Manifest, prefix string) string {
	// The candidate contract projects the same mapping keys as the operator.
	for name := range candidate.OperatorEnvironment() {
		if strings.HasPrefix(name, prefix) {
			return name
		}
	}
	return ""
}

func validatePlatformChange(from, to aiv1.AIPlatform, profiles []string, provider string, fromCandidate, toCandidate *candidatecontract.Manifest, fromApproval, toApproval CandidateApproval) (int, error) {
	if from.APIVersion != aiv1.GroupVersion.String() || from.Kind != "AIPlatform" || to.APIVersion != from.APIVersion || to.Kind != from.Kind {
		return -1, fmt.Errorf("both transition inputs must be ai.splunk.com/v1 AIPlatform documents")
	}
	if len(validation.IsDNS1123Subdomain(from.Name)) != 0 || len(validation.IsDNS1123Label(from.Namespace)) != 0 ||
		from.Name != to.Name || from.Namespace != to.Namespace || from.UID == "" || from.ResourceVersion == "" || from.DeletionTimestamp != nil {
		return -1, fmt.Errorf("use the current AIPlatform export and retain its name and namespace")
	}
	profile := string(from.Spec.ResolvedProfile())
	allowed := false
	for _, candidate := range profiles {
		allowed = allowed || profile == candidate
	}
	if !allowed {
		return -1, fmt.Errorf("the current platform profile is outside the transition approval")
	}
	index := -1
	for i, feature := range from.Spec.Features {
		if feature.Name == "agentruntime" && feature.Provider == provider {
			if index != -1 {
				return -1, fmt.Errorf("the approved provider must identify exactly one AgentRuntime feature")
			}
			index = i
		}
	}
	if index == -1 || len(from.Spec.Features) != len(to.Spec.Features) {
		return -1, fmt.Errorf("the approved AgentRuntime feature must be present on both sides")
	}

	old, next := from.Spec.Features[index], to.Spec.Features[index]
	if old.RuntimeVersion != fromCandidate.Spec.RuntimeVersion || next.RuntimeVersion != toCandidate.Spec.RuntimeVersion {
		return -1, fmt.Errorf("the AIPlatform runtime versions do not match the approved direction")
	}
	if len(validation.IsDNS1123Subdomain(old.CheckpointDbSecretRef)) != 0 {
		return -1, fmt.Errorf("the current AgentRuntime must reference a valid checkpoint Secret name")
	}
	if err := validateLogLevel(old.Env, fromApproval.LogLevel); err != nil {
		return -1, err
	}
	if err := validateLogLevel(next.Env, toApproval.LogLevel); err != nil {
		return -1, err
	}

	// Compare the typed specs after normalizing just the version and the approved
	// log setting. This guard also retains the profile, provider, schema retry
	// identifier, TLS and checkpoint references, plus all sibling configuration.
	nextSpec := to.Spec.DeepCopy()
	nextSpec.Features[index].RuntimeVersion = old.RuntimeVersion
	nextEnv := maps.Clone(next.Env)
	delete(nextEnv, logLevelKey)
	if level, present := old.Env[logLevelKey]; present {
		if nextEnv == nil {
			nextEnv = make(map[string]string)
		}
		nextEnv[logLevelKey] = level
	}
	if len(old.Env) == 0 && len(nextEnv) == 0 {
		nextEnv = old.Env
	}
	nextSpec.Features[index].Env = nextEnv
	if !reflect.DeepEqual(&from.Spec, nextSpec) {
		return -1, fmt.Errorf("only the approved runtimeVersion and LOG_LEVEL may change")
	}
	return index, nil
}

func validateLogLevel(env map[string]string, approved string) error {
	if errs := credentials.ValidatePostgresEnvironment(env, field.NewPath("env")); len(errs) != 0 {
		return fmt.Errorf("checkpoint connection settings must come from the checkpoint Secret")
	}
	level, present := env[logLevelKey]
	if present != (approved != "") || level != approved {
		return fmt.Errorf("the runtime LOG_LEVEL does not match the transition approval")
	}
	return nil
}

// verifyStagingAddition prevents replacing the active template or moving a
// shared image reference while adding the previously absent target version.
func verifyStagingAddition(current, proposed *appsv1.Deployment, targetKey string) error {
	if current.APIVersion != "apps/v1" || current.Kind != "Deployment" || current.Name == "" || current.Namespace == "" ||
		current.Name != proposed.Name || current.Namespace != proposed.Namespace {
		return fmt.Errorf("operator staging inputs must name the same live apps/v1 Deployment")
	}
	comparison := proposed.Spec.DeepCopy()
	manager := managerIndex(comparison)
	if manager < 0 {
		return fmt.Errorf("operator Deployment has no manager container")
	}
	container := &comparison.Template.Spec.Containers[manager]
	originalLength := len(container.Env)
	container.Env = slices.DeleteFunc(container.Env, func(env corev1.EnvVar) bool { return env.Name == targetKey })
	if originalLength-len(container.Env) != 1 || !equality.Semantic.DeepEqual(&current.Spec, comparison) {
		return fmt.Errorf("operator staging may only add the new target base mapping")
	}
	return nil
}

func managerIndex(spec *appsv1.DeploymentSpec) int {
	return slices.IndexFunc(spec.Template.Spec.Containers, func(container corev1.Container) bool { return container.Name == "manager" })
}

func verifyStagedImages(ctx context.Context, reg imagesnapshot.Registry, operator *appsv1.Deployment, baseline, target *candidatecontract.Manifest, approved Approval) (map[string]string, error) {
	if operator.APIVersion != "apps/v1" || operator.Kind != "Deployment" {
		return nil, fmt.Errorf("a staged operator apps/v1 Deployment is required")
	}
	manager := managerIndex(&operator.Spec)
	if manager < 0 {
		return nil, fmt.Errorf("operator Deployment has no manager container")
	}
	staged := operator.Spec.Template.Spec.Containers[manager].Env
	lookup := func(key string) (string, error) {
		found := ""
		for _, variable := range staged {
			if variable.Name != key {
				continue
			}
			if found != "" || variable.ValueFrom != nil || variable.Value == "" {
				return "", fmt.Errorf("operator mapping %s must have one literal value", key)
			}
			found = variable.Value
		}
		if found == "" {
			return "", fmt.Errorf("operator mapping %s is missing", key)
		}
		return found, nil
	}

	verified := map[string]string{}
	carrier := baseline.Spec.Components["launchpadCarrier"]
	loader, err := lookup(candidateEnvKey(baseline, "RELATED_AGENT_RUNTIME_MODULE_PROVIDER_"))
	if err != nil {
		return nil, err
	}
	if loader != carrier.AgentModule {
		return nil, fmt.Errorf("the staged provider loader differs from the approved contract")
	}
	for _, image := range []struct{ name, key, digest string }{
		{"baseline", baseVersionKey(baseline), approved.Baseline.BaseDigest},
		{"target", baseVersionKey(target), approved.Target.BaseDigest},
		{"carrier", candidateEnvKey(baseline, "RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_"), approved.CarrierDigest},
		{"schema", "RELATED_IMAGE_AGENT_RUNTIME_SCHEMA_SETUP", approved.SchemaDigest},
		{"slim", "RELATED_IMAGE_SLIM_API", approved.SLIMDigest},
	} {
		ref, err := lookup(image.key)
		if err != nil {
			return nil, err
		}
		parsed, err := imagesnapshot.ParseRef(ref)
		if err != nil || parsed.String() != ref || parsed.Digest != image.digest {
			return nil, fmt.Errorf("staged %s image must use the approved immutable reference", image.name)
		}
		description, err := reg.Describe(ctx, ref)
		if err != nil || description == nil {
			return nil, fmt.Errorf("could not resolve the staged %s image from its configured registry", image.name)
		}
		if description.Digest != image.digest || description.PlatformDigests[imagesnapshot.Platform] != image.digest {
			return nil, fmt.Errorf("staged %s image does not resolve to the approved linux/amd64 manifest", image.name)
		}
		verified[image.name] = ref
	}
	return verified, nil
}
