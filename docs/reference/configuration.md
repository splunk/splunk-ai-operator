---
title: Configuration reference
parent: Reference
nav_order: 4
description: "Where the installer configuration templates are and what each section controls."
---

# Configuration reference

The installer reads one YAML file that you copy from a template in `tools/ai-tier-cluster-setup` and edit.

| Path | Template | Full reference |
|---|---|---|
| Bare metal or VMs, internet connected | `k0s-cluster-config.yaml` | [k0s configuration reference](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/k0s-readme.md#configuration-reference) |
| Bare metal or VMs, air-gapped | `k0s-airgapped-config.yaml` | Same, plus the [images section](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/k0s-readme.md#images-section) |
| Cisco AI POD (OpenShift) | The OpenShift configuration template described in the OpenShift guide | [OpenShift configuration reference](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/openshift-readme.md#configuration-reference) |

## Settings in the k0s configuration

Replace every value marked `CHANGE THIS` in the template. The main settings:

| Setting | Controls | Default in the template |
|---|---|---|
| `cluster.name`, `cluster.sshUser`, `cluster.sshKeyPath` | Cluster name, and how the installer reaches the nodes over SSH | |
| `cluster.airgap` | Air-gapped mode | `true` in `k0s-airgapped-config.yaml` only |
| `nodes.controllers`, `nodes.cpuWorkers`, `nodes.gpuWorkers` | How many nodes of each role | 1, 1, 2 |
| `nodes.existingIPs.controllers`, `nodes.existingIPs.workers` | Node addresses. List CPU workers first, then GPU workers. | |
| `storage.objectStore` | Bucket `type` (`aws`, `s3compat`, `minio`, or `seaweedfs`), `bucket`, `endpoint`, and credentials | `minio` |
| `storage.modelStaging.enabled` | Whether a silent install downloads and stages models. An interactive install asks instead. | `false` |
| `images.registry` | Registry for images without a full registry path. Your private registry when air-gapped. | Empty |
| `images.registryInsecure` | Whether the registry serves plain HTTP | `true` |
| `aiPlatform.defaultAcceleratorType` | GPU type: `L40S`, `H100`, or `RTX_PRO_6000_BLACKWELL` | `L40S` |
| `aiPlatform.scaleFactor` | Capacity multiple. See [Scale AI Tier](../operate/scale.md). | 1 |
| `aiPlatform.serviceTemplate` | How the endpoints are exposed: `NodePort` on `nodePort` (AI Assistant) and `slimNodePort` (AI Toolkit) | `NodePort`, 30080, 30081 |
| `splunk.enabled` | Deploy an in-cluster Splunk for testing | `true` |
| `splunk.trustedIssuers` | Issuers of the Splunk deployments AI Tier trusts. See [Set up trust with your search head](../connect/splunk-enterprise.md). | Empty |
| `imagePullSecrets` | Credentials for private registries | |

{: .warning }
`images.registryInsecure` defaults to `true` in the template. Set it to `false` for any registry that serves HTTPS, including Docker Hub, Amazon ECR, and Harbor.

{: .note }
To connect your existing Splunk Enterprise instead of the in-cluster test Splunk, set `splunk.enabled: false` and list your search head's issuer under `splunk.trustedIssuers`.

The OpenShift settings are described in [Install on Cisco AI POD](../install/ai-pod-openshift.md#step-4-configure).
