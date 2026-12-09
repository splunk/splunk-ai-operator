---
title: Cisco AI POD (OpenShift)
parent: Install
nav_order: 3
description: "Install AI Tier on a Cisco AI POD for Splunk running OpenShift, internet connected or air-gapped."
---

# Install on Cisco AI POD for Splunk

**You are here:** steps 3 to 5 of [Install in 7 steps](../get-started/install-in-7-steps.md). Before you start, finish steps 1 and 2: [choose your path](../get-started/choose-your-path.md) and [plan your deployment](../get-started/plan.md).

Use this guide to install AI Tier on the OpenShift cluster of a Cisco AI POD for Splunk, internet connected or air-gapped. AI Tier is qualified on OpenShift 4.21 with RHCOS amd64 nodes.

{: .important }
Choose internet connected or air-gapped before you install. This release doesn't document how to switch an existing installation from one to the other.

## Before you begin

- The AI POD's OpenShift Container Platform 4.21.x cluster is installed and healthy. Cisco's [AI POD OpenShift installation guide](https://www.cisco.com/c/en/us/td/docs/unified_computing/ucs/UCS_CVDs/flexpod_aipod_training_manual.html#OpenShiftInstallationandConfiguration) covers that part.
- You're logged in with `oc login` as a cluster-admin.
- At least one AI Tier worker meets the [AI POD hardware requirements](../reference/hardware-gpus.md#cisco-ai-pod-for-splunk), with 2 × NVIDIA RTX PRO 6000 Blackwell GPUs. Other GPU models aren't [qualified](../reference/glossary.md#qualified) on this path.
- An S3-compatible bucket with its endpoint and credentials.
- An installer host:
  - **Internet connected:** RHEL 9.8, RHEL 10.2, or macOS.
  - **Air-gapped:** RHEL 9.8 or RHEL 10.2. The mirroring tool, `oc-mirror` v2, runs only on Linux.
- On the installer host: `oc`, `yq` v4, `helm`, `jq`, `curl`, `timeout`, `python3`, and `tar`. Add `mc` for MinIO, SeaweedFS, or other S3-compatible storage, or `aws` for Amazon S3.
- **Air-gapped only:**
  - A private registry the cluster pulls from, with credentials that let `oc-mirror` push to it.
  - Every AI Tier application image copied into that registry. See [Mirror container images](k0s-air-gapped.md#mirror-container-images) for the image list.
  - Enough disk on the installer host for the mirrored content.

### How OpenShift differs from the k0s path

| Area | k0s (bare metal or VMs) | OpenShift (AI POD) |
|---|---|---|
| Kubernetes cluster | Built by the AI Tier installer | Already provided by the AI POD |
| GPU drivers | Installed by the AI Tier installer | NVIDIA GPU Operator and Node Feature Discovery, installed by the AI Tier installer |
| Pod security | Kubernetes defaults | Security Context Constraints (SCCs) |
| How endpoints are exposed | NodePorts | OpenShift Routes (HTTP) |
| Command-line tool | `kubectl` | `oc` |

## Step 3: Get the installer

<!-- BEGIN GENERATED: clone -->

```bash
git clone -b release/v1.0.1 --single-branch https://github.com/splunk/splunk-ai-operator.git
cd splunk-ai-operator/tools/ai-tier-cluster-setup
```

Use this ref for AI Tier 1.0.1. Every command on this site assumes it.

<!-- END GENERATED: clone -->

## Step 4: Configure

1. Copy the template:

   ```bash
   cp openshift-cluster-config.yaml my-openshift-cluster-config.yaml
   export CONFIG_FILE="$PWD/my-openshift-cluster-config.yaml"
   chmod 600 "$CONFIG_FILE"
   ```

2. Edit the copy. The settings that matter most:

   | Setting | What to set |
   |---|---|
   | `cluster.airgap` | `false` for internet connected, `true` for air-gapped |
   | `kubernetes.namespace` | The namespace for AI Tier. The default is `ai-platform`. |
   | `openshift.nodeLabelStrategy` | `manual` to use only the nodes you list, or `auto` for all workers |
   | `openshift.nodes` | The AI Tier worker names, when the strategy is `manual` |
   | `openshift.routes.saia.enabled`, `openshift.routes.slim.enabled` | `true`, so Splunk can reach the AI Assistant and AI Toolkit endpoints |
   | `images.*` | The application images. For air-gapped installs, the copies in your registry. |
   | `images.registryInsecure` | `false` for an HTTPS registry. The default, `true`, is only for a plain-HTTP registry. |
   | `storage.storageClass`, `storage.objectStore.*` | A storage class, and your bucket's type, name, endpoint, and credentials |
   | `storage.modelStaging.enabled` | `true` to have the installer download and stage missing models |
   | `splunk.enabled` | `false` to connect your existing Splunk Enterprise. Only `true` deploys the in-cluster Splunk for testing. |
   | `splunk.trustedIssuers` | Your search head's issuer, for example `https://splunk.example.com:8089`. See [Set up trust with your search head](../connect/splunk-enterprise.md). |
   | `aiPlatform.defaultAcceleratorType` | Must be `RTX_PRO_6000_BLACKWELL` |
   | `aiPlatform.scaleFactor` | `1` for the minimum deployment. See [Scale AI Tier](../operate/scale.md). |

   Every field is described in the [OpenShift configuration reference](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/openshift-readme.md#configuration-reference).

## Step 5: Validate and install

Run all commands from `tools/ai-tier-cluster-setup`.

1. Validate the configuration. It changes nothing on the cluster. Fix everything it reports.

   ```bash
   ./openshift_with_stack.sh validate
   ```

2. Install:

   ```bash
   ./openshift_with_stack.sh install
   ```

   The installer runs preflight checks, stages missing models if you enabled that, installs the operators and AI Tier, waits until everything is ready, and prints the AI Assistant and AI Toolkit endpoints.

   With `cluster.airgap: true`, the installer first uses `oc-mirror` to copy the OpenShift dependencies into your registry: Node Feature Discovery, the NVIDIA GPU Operator, cert-manager, the Local Path Provisioner, the KubeRay and OpenTelemetry operators, and their images. It then continues the normal install. You don't run a separate bundle step.

3. [Check the platform](verify.md), using `oc`. On OpenShift the combined check is:

   ```bash
   ./openshift_with_stack.sh verify-pods
   ```

## Next step

Step 6: [Connect Splunk](../connect/index.md). On OpenShift, your AI Tier endpoints are Routes. See [Find your AI Tier endpoints](../connect/endpoints.md#cisco-ai-pod-openshift).

## More detail

The [complete OpenShift guide](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/openshift-readme.md) covers SCCs, GPU Operator settings, storage and SELinux, and uninstall. You don't need it for a standard install.
