/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

var _ = Describe("AIPlatform Webhook", func() {
	var (
		obj       *aiv1.AIPlatform
		oldObj    *aiv1.AIPlatform
		validator AIPlatformCustomValidator
		defaulter AIPlatformCustomDefaulter
	)

	BeforeEach(func() {
		obj = &aiv1.AIPlatform{}
		oldObj = &aiv1.AIPlatform{}
		validator = AIPlatformCustomValidator{}
		Expect(validator).NotTo(BeNil(), "Expected validator to be initialized")
		defaulter = AIPlatformCustomDefaulter{}
		Expect(defaulter).NotTo(BeNil(), "Expected defaulter to be initialized")
		Expect(oldObj).NotTo(BeNil(), "Expected oldObj to be initialized")
		Expect(obj).NotTo(BeNil(), "Expected obj to be initialized")
	})

	AfterEach(func() {})

	Context("When creating AIPlatform under Defaulting Webhook", func() {})

	Context("When creating or updating AIPlatform under Validating Webhook", func() {
		// --- vaultFilePath security tests (VULN-87311) ---

		Describe("vaultFilePath validation", func() {
			fldPath := field.NewPath("spec").Child("splunkConfiguration")

			// findErr returns the first field.Error whose Field contains substr.
			findErr := func(errs field.ErrorList, fieldSubstr string) *field.Error {
				for _, e := range errs {
					if strings.Contains(e.Field, fieldSubstr) {
						return e
					}
				}
				return nil
			}

			It("should reject secretSource=vault with no vaultFilePath", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:      "http://splunk:8088",
					SecretSource:  aiv1.SecretSourceVault,
					VaultFilePath: "",
				}
				errs := validator.validateSplunkConfiguration(splunkConfig, false, fldPath)
				e := findErr(errs, "vaultFilePath")
				Expect(e).NotTo(BeNil(), "expected a vaultFilePath error")
				Expect(e.Detail).To(ContainSubstring("required"))
			})

			It("should reject vaultFilePath pointing at the SA token (VULN-87311 PoC path)", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:      "http://splunk:8088",
					SecretSource:  aiv1.SecretSourceVault,
					VaultFilePath: "/var/run/secrets/kubernetes.io/serviceaccount/token",
				}
				errs := validator.validateSplunkConfiguration(splunkConfig, false, fldPath)
				e := findErr(errs, "vaultFilePath")
				Expect(e).NotTo(BeNil(), "expected a vaultFilePath error")
				Expect(e.Detail).To(ContainSubstring("/vault/secrets/"))
			})

			It("should reject vaultFilePath with traversal sequence", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:      "http://splunk:8088",
					SecretSource:  aiv1.SecretSourceVault,
					VaultFilePath: "/vault/secrets/../../../etc/passwd",
				}
				errs := validator.validateSplunkConfiguration(splunkConfig, false, fldPath)
				e := findErr(errs, "vaultFilePath")
				Expect(e).NotTo(BeNil(), "expected a vaultFilePath error")
				Expect(e.Detail).To(ContainSubstring(".."))
			})

			It("should reject path that starts with /vault/secrets but is not under it", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:      "http://splunk:8088",
					SecretSource:  aiv1.SecretSourceVault,
					VaultFilePath: "/vault/secrets-evil/token",
				}
				errs := validator.validateSplunkConfiguration(splunkConfig, false, fldPath)
				e := findErr(errs, "vaultFilePath")
				Expect(e).NotTo(BeNil(), "expected a vaultFilePath error")
				Expect(e.Detail).To(ContainSubstring("/vault/secrets/"))
			})

			It("should accept a valid vaultFilePath under /vault/secrets/", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:      "http://splunk:8088",
					SecretRef:     corev1.SecretReference{Name: "my-secret"},
					SecretSource:  aiv1.SecretSourceVault,
					VaultFilePath: "/vault/secrets/splunk-hec-token",
				}
				errs := validator.validateSplunkConfiguration(splunkConfig, false, fldPath)
				for _, e := range errs {
					Expect(e.Field).NotTo(ContainSubstring("vaultFilePath"))
				}
			})

			It("should not validate vaultFilePath when secretSource is not vault", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:      "http://splunk:8088",
					SecretRef:     corev1.SecretReference{Name: "my-secret"},
					SecretSource:  aiv1.SecretSourceKubernetes,
					VaultFilePath: "/etc/passwd",
				}
				errs := validator.validateSplunkConfiguration(splunkConfig, false, fldPath)
				for _, e := range errs {
					Expect(e.Field).NotTo(ContainSubstring("vaultFilePath"))
				}
			})

			It("should accept an empty Splunk config (Splunk disabled)", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{}
				errs := validator.validateSplunkConfiguration(splunkConfig, false, fldPath)
				Expect(errs).To(BeEmpty(), "empty Splunk config must be admitted (Splunk optional)")
			})

			It("should accept a Vault source without secretRef when OpenTelemetry is disabled", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:      "https://splunk:8089",
					SecretSource:  aiv1.SecretSourceVault,
					VaultFilePath: "/vault/secrets/splunk-hec-token",
				}

				Expect(validator.validateSplunkConfiguration(splunkConfig, false, fldPath)).To(BeEmpty())
			})

			DescribeTable("should require a Kubernetes secretRef for the OpenTelemetry collector with Vault",
				func(splunkConfig aiv1.SplunkConfigurationSpec) {
					splunkConfig.SecretSource = aiv1.SecretSourceVault
					splunkConfig.VaultFilePath = "/vault/secrets/splunk-hec-token"

					errs := validator.validateSplunkConfiguration(&splunkConfig, true, fldPath)

					Expect(errs).To(HaveLen(1))
					Expect(errs[0].Field).To(Equal("spec.splunkConfiguration.secretRef.name"))
					Expect(errs[0].Type).To(Equal(field.ErrorTypeRequired))

					splunkConfig.SecretRef.Name = "splunk-hec"
					Expect(validator.validateSplunkConfiguration(&splunkConfig, true, fldPath)).To(BeEmpty())
				},
				Entry("with an explicit endpoint", aiv1.SplunkConfigurationSpec{Endpoint: "https://splunk:8089"}),
				Entry("with a Splunk CR reference", aiv1.SplunkConfigurationSpec{
					SplunkCustomResourceRef: corev1.ObjectReference{Name: "splunk-standalone"},
				}),
			)
		})

		Describe("Splunk issuer validation", func() {
			fldPath := field.NewPath("spec").Child("splunkConfiguration")

			It("should accept an endpoint and CA reference without a HEC secret when OpenTelemetry is disabled", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:  "https://splunk:8089",
					CACertRef: &corev1.LocalObjectReference{Name: "splunk-issuer-ca"},
				}

				Expect(validator.validateSplunkConfiguration(splunkConfig, false, fldPath)).To(BeEmpty())
			})

			It("should accept a Kubernetes source using the default HEC secret name when OpenTelemetry is enabled", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:     "https://splunk:8089",
					SecretSource: aiv1.SecretSourceKubernetes,
				}

				Expect(validator.validateSplunkConfiguration(splunkConfig, true, fldPath)).To(BeEmpty())
			})
		})

		Describe("hecEndpoint validation", func() {
			fldPath := field.NewPath("spec").Child("splunkConfiguration")

			for _, withSecret := range []bool{false, true} {
				withSecret := withSecret
				description := " without secretRef"
				if withSecret {
					description = " with secretRef"
				}
				It("should reject hecEndpoint without a management/JWKS source"+description, func() {
					splunkConfig := &aiv1.SplunkConfigurationSpec{
						HECEndpoint: "http://splunk:8088",
					}
					if withSecret {
						splunkConfig.SecretRef.Name = "splunk-hec"
					}

					errs := validator.validateSplunkConfiguration(splunkConfig, true, fldPath)

					Expect(errs).To(HaveLen(1))
					Expect(errs[0].Field).To(Equal("spec.splunkConfiguration.hecEndpoint"))
					Expect(errs[0].Detail).To(ContainSubstring("endpoint or splunkCustomResourceRef.name"))
				})
			}

			It("should accept hecEndpoint with endpoint and secretRef", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					Endpoint:    "https://splunk:8089",
					HECEndpoint: "https://splunk:8088",
				}
				splunkConfig.SecretRef.Name = "splunk-hec"

				Expect(validator.validateSplunkConfiguration(splunkConfig, true, fldPath)).To(BeEmpty())
			})

			It("should accept hecEndpoint with a Splunk CR reference", func() {
				splunkConfig := &aiv1.SplunkConfigurationSpec{
					HECEndpoint: "https://splunk:8088",
				}
				splunkConfig.SplunkCustomResourceRef.Name = "splunk-standalone"

				Expect(validator.validateSplunkConfiguration(splunkConfig, true, fldPath)).To(BeEmpty())
			})
		})

		Describe("scaleFactor validation", func() {
			sfPath := field.NewPath("spec").Child("scaleFactor")

			It("should reject scaleFactor of 0", func() {
				zero := int32(0)
				errs := validator.validateScaleFactor(&zero, sfPath)
				Expect(errs).NotTo(BeEmpty(), "expected a scaleFactor error")
				Expect(errs[0].Detail).To(ContainSubstring("at least 1"))
			})

			It("should reject a negative scaleFactor", func() {
				neg := int32(-1)
				errs := validator.validateScaleFactor(&neg, sfPath)
				Expect(errs).NotTo(BeEmpty(), "expected a scaleFactor error")
				Expect(errs[0].Detail).To(ContainSubstring("at least 1"))
			})

			It("should accept a scaleFactor of 1", func() {
				one := int32(1)
				errs := validator.validateScaleFactor(&one, sfPath)
				Expect(errs).To(BeEmpty())
			})

			It("should accept an unset scaleFactor (defaults to 1)", func() {
				errs := validator.validateScaleFactor(nil, sfPath)
				Expect(errs).To(BeEmpty())
			})
		})

		Describe("feature validation", func() {
			featuresPath := field.NewPath("spec").Child("features")

			It("should accept multiple agentruntime features when providers differ", func() {
				errs := validator.validateFeatures([]aiv1.FeatureSpec{
					{
						Name:                  "agentruntime",
						Provider:              "mltk",
						CheckpointDbSecretRef: "mltk-postgres",
						NetworkPolicy:         agentRuntimePolicyForAdmission(),
					},
					{
						Name:                  "agentruntime",
						Provider:              "seca",
						CheckpointDbSecretRef: "seca-postgres",
						NetworkPolicy:         agentRuntimePolicyForAdmission(),
					},
				}, featuresPath)
				Expect(errs).To(BeEmpty())
			})

			It("should reject duplicate agentruntime providers", func() {
				errs := validator.validateFeatures([]aiv1.FeatureSpec{
					{
						Name:                  "agentruntime",
						Provider:              "mltk",
						CheckpointDbSecretRef: "mltk-postgres",
					},
					{
						Name:                  "agentruntime",
						Provider:              "mltk",
						CheckpointDbSecretRef: "other-postgres",
					},
				}, featuresPath)
				Expect(errs).NotTo(BeEmpty())
				Expect(errs.ToAggregate().Error()).To(ContainSubstring("Duplicate value"))
			})

			It("should require provider, checkpoint secret and network policy for agentruntime", func() {
				errs := validator.validateFeatures([]aiv1.FeatureSpec{
					{Name: "agentruntime"},
				}, featuresPath)
				Expect(errs.ToAggregate().Error()).To(ContainSubstring("provider"))
				Expect(errs.ToAggregate().Error()).To(ContainSubstring("checkpointDbSecretRef"))
				Expect(errs.ToAggregate().Error()).To(ContainSubstring("spec.features[0].networkPolicy"))
			})

			It("should continue to reject duplicate non-provider feature names", func() {
				errs := validator.validateFeatures([]aiv1.FeatureSpec{
					{Name: "saia"},
					{Name: "saia"},
				}, featuresPath)
				Expect(errs).NotTo(BeEmpty())
				Expect(errs.ToAggregate().Error()).To(ContainSubstring("Duplicate value"))
			})
		})
	})
})
