# Splunk AI Tier on OpenShift (AI POD)

This guide explains how to install Splunk AI Tier (AI POD) on an existing
OpenShift cluster and connect Splunk AI Assistant and Splunk AI Toolkit.

For the condensed installation checklist, see
[`openshift-quick-reference.md`](./openshift-quick-reference.md).

> [!IMPORTANT]
> The installer deploys AI POD workloads and supporting operators. It does not
> create, upgrade, or remove the OpenShift cluster itself.

## Contents

- [Overview](#overview)
  - [What the installer deploys](#what-the-installer-deploys)
  - [How OpenShift differs from k0s](#how-openshift-differs-from-k0s)
- [Architecture](#architecture)
- [Requirements](#requirements)
- **Deploy**
  - [Prepare the configuration](#prepare-the-configuration)
  - [Configuration reference](#configuration-reference)
  - [Image pull secrets and registry access](#image-pull-secrets-and-registry-access)
  - [Installation flow](#installation-flow)
  - [Installer command reference](#installer-command-reference)
  - [Standard deployment (internet-connected)](#standard-deployment-internet-connected)
  - [Air-gapped deployment](#air-gapped-deployment)
  - [Upgrade on the minimum two-GPU deployment](#upgrade-on-the-minimum-two-gpu-deployment)
  - [Model staging](#model-staging)
  - [Verify and access the deployment](#verify-and-access-the-deployment)
- **Configure and operate**
  - [Splunk integration and authentication](#splunk-integration-and-authentication)
  - [Advanced topics](#advanced-topics)
  - [Default services and ports](#default-services-and-ports)
  - [Security and production considerations](#security-and-production-considerations)
    - [Data handling and retention](#data-handling-and-retention)
  - [Troubleshooting](#troubleshooting)
    - [OpenShift troubleshooting guide](./openshift-troubleshooting.md)
  - [Uninstall](#uninstall)

## Overview

### What the installer deploys

`openshift_with_stack.sh install` deploys the following components:

| Component | Namespace | Method |
|---|---|---|
| Node Feature Discovery Operator | `openshift-nfd` | Operator Lifecycle Manager |
| NVIDIA GPU Operator | `nvidia-gpu-operator` | Operator Lifecycle Manager |
| Local Path Provisioner | `local-path-storage` | Manifest |
| cert-manager | `cert-manager` | Manifest |
| OpenTelemetry Operator | `opentelemetry-operator-system` | Helm |
| KubeRay Operator | `ray-system` | Helm |
| Splunk AI Operator | `splunk-ai-operator-system` | Manifest |
| Splunk Operator | `splunk-operator` | Manifest |
| Splunk Standalone, Ray, Weaviate, SAIA, and SLIM | `ai-platform` | Operators and custom resources |
| SAIA and SLIM Routes | `ai-platform` | HTTP OpenShift Routes |

The workload namespace is configurable and defaults to `ai-platform`.

### How OpenShift differs from k0s

| Concern | k0s | OpenShift |
|---|---|---|
| Cluster provisioning | Installer creates the cluster | Installer uses an existing cluster |
| Pod security | Kubernetes Pod Security Admission | OpenShift Security Context Constraints |
| Node Feature Discovery and NVIDIA GPU Operator | Helm | Operator Lifecycle Manager Subscriptions |
| External SAIA and SLIM access | MetalLB LoadBalancer | HTTP OpenShift Routes |
| Local storage | Local Path Provisioner | Local Path Provisioner with SELinux relabeling |
| Primary CLI | `kubectl` | `oc` |

## Architecture

```mermaid
flowchart TB
  subgraph CUSTOMER[Customer environment]
    direction LR
    USER[User browser]
    SPLUNK[Existing Splunk Enterprise<br/>AI Assistant and AI Toolkit]
    USER -->|opens Splunk Web| SPLUNK
  end

  subgraph OCP[AI POD on OpenShift]
    direction TB

    subgraph INGRESS[Published endpoints through OpenShift ingress]
      direction LR
      SAIA_ROUTE[SAIA HTTP Route<br/>browser endpoint]
      SLIM_ROUTE[SLIM HTTP Route<br/>AITK endpoint]
    end

    subgraph SERVICES[AI services]
      direction LR
      SAIA[SAIA Service<br/>v1 and v2 APIs]
      SLIM[SLIM Service<br/>AITK model access]
    end

    subgraph RUNTIME[Model and data layer]
      direction LR
      RAY[Ray model serving<br/>GPU workloads]
      WEAVIATE[Weaviate<br/>vector database]
    end

    SAIA_ROUTE --> SAIA
    SLIM_ROUTE --> SLIM
    SAIA --> RAY
    SLIM --> RAY
    SAIA --> WEAVIATE
  end

  USER -->|AI Assistant browser request| SAIA_ROUTE
  SPLUNK -->|AI Toolkit request| SLIM_ROUTE
  SAIA -->|JWT validation, port 8089| SPLUNK
  SLIM -->|JWT validation, port 8089| SPLUNK

  subgraph DEPENDENCIES[External dependencies]
    direction LR
    OBJECT_STORE[(S3-compatible<br/>object store)]
    REGISTRY[(OCI image<br/>registry)]
  end

  RAY -->|model artifacts| OBJECT_STORE
  SAIA -->|runtime state| OBJECT_STORE
  REGISTRY -.->|deployment-time image pulls| OCP
```

- **External Splunk:** Splunk AI Assistant and Splunk AI Toolkit run in the
  existing customer-managed Splunk Enterprise deployment.
- **Routes:** the published SAIA and SLIM endpoints are HTTP OpenShift Route
  resources handled by the shared ingress router, not separate application
  workloads. The user's browser calls the SAIA Route, while Splunk AI Toolkit
  calls the SLIM Route from Splunk Enterprise.
- **Ray** runs the model-serving head and GPU worker workloads.
- **Weaviate** stores vector data and is initialized by a post-install job.
- **SAIA** provides the Splunk AI Assistant API and retrieval-augmented
  generation workflow. One SAIA Route exposes both API versions; internal path
  routing sends each request to the appropriate API.
- **SLIM** provides model discovery and inference for Splunk AI Toolkit.
- **Splunk authentication:** SAIA and SLIM validate Splunk JWTs against the
  configured external Splunk management issuer on port 8089.
- **Object storage** contains model artifacts and persistent SAIA runtime data.

## Requirements

### OpenShift cluster

- OpenShift Container Platform **4.21.x**.
- The qualified OpenShift node OS is Red Hat Enterprise Linux CoreOS (RHCOS)
  **9.6.20260407-0 (Plow)** on **amd64**. The installer validates the RHCOS
  operating-system family and amd64 architecture.
- At least one OpenShift worker node.
- `cluster-admin` access. The installer creates cluster-scoped resources,
  installs operators, labels nodes, and grants Security Context Constraints.
- Network connectivity from the installer machine to the OpenShift API,
  configured image registry, and object store.

> [!NOTE]
> This installer is qualified for OpenShift 4.21. Setting another version in
> the configuration does not add support for that OpenShift release.

### Infrastructure references

Provision the OpenShift cluster and Cisco UCS hardware before running the AI
POD installer:

- [OpenShift installation and configuration](https://www.cisco.com/c/en/us/td/docs/unified_computing/ucs/UCS_CVDs/flexpod_aipod_training_manual.html#OpenShiftInstallationandConfiguration)
- [Cisco UCS C845A M8 Rack Server](https://www.cisco.com/c/en/us/products/collateral/servers-unified-computing/ucs-c-series-rack-servers/ucs-c845a-m8-rack-server-ds.html)

The OpenShift reference includes an infrastructure example based on different
GPU hardware. It does not replace the AI POD requirements below. The qualified
AI POD configuration uses a Cisco UCS C845A M8 with two NVIDIA RTX PRO 6000
Blackwell GPUs.

### Minimum deployment requirements

The qualified minimum deployment uses one shared AI-tier worker node for CPU
and GPU workloads. That node must provide at least:

- 256 GiB system RAM
- 1 TiB (1024 GiB) available workload disk
- 2 × NVIDIA RTX PRO 6000 Blackwell GPUs with 96 GB VRAM each (192 GB
  total), using accelerator profile `RTX_PRO_6000_BLACKWELL`
- 64 allocatable vCPU

> [!IMPORTANT]
> Disk values are usable capacity available immediately before installation,
> not advertised drive size. A 1 TB drive provides about 931 GiB before
> formatting and does not meet the 1024 GiB minimum. Storage must cover
> `/var/lib/containers` and `/opt/local-path-provisioner`, or provide equivalent
> capacity for both.

Other GPU models or equivalent aggregate VRAM configurations are not qualified
for this OpenShift workflow. When more than one AI-tier node is selected, CPU
and GPU workloads still share one node pool. The workload-disk minimum applies
separately to every selected AI-tier node. GPU capacity cannot be combined
across nodes to satisfy one pod; a Ray worker requesting two GPUs must fit on
one node with two GPUs available.

Installer preflight verifies available space on the filesystem containing
`/var/lib/containers`, or `/` when that directory is absent, on every selected
AI-tier node. It does not separately measure `/opt/local-path-provisioner` when
that path uses another filesystem. It also does not verify the required CPU,
system RAM, physical GPU model, GPU count, or GPU memory; the customer must
confirm those capacities before installation. The later NVIDIA GPU readiness
check confirms only that the cluster exposes allocatable `nvidia.com/gpu`
capacity.

### Reference AI worker hardware for the minimum deployment

**Shared AI-tier worker:** one Cisco UCS C845A M8 AI Server

| Resource | Configuration |
|---|---|
| Memory | 8 × `CAI-MRX64G2RE5` — 512 GB installed |
| CPU | 2 × `CAI-CPU-A9375F` — 64 physical cores / 128 threads |
| GPU | 2 × `CAI-GPU-RTXP6000` — 192 GB total VRAM |
| Boot storage | 2 × `CAI-M2-960G` with `CAI-M2-HWRAID`, RAID 1 — 1.92 TB raw / 960 GB usable |
| Workload storage | Dedicated enterprise NVMe providing at least 1 TiB available |

The AI worker's boot pair does not satisfy the workload-disk requirement.
Provide separate workload storage.

### Scaling the deployment

`aiPlatform.scaleFactor` is an optional global integer capacity multiplier,
with a default and minimum value of `1`. It increases model replicas and GPU
workers; it does not create hardware. Plan CPU, memory, GPU, and storage
capacity before increasing it. The installer enforces a minimum of
`1024 GiB × scaleFactor` on the container-storage filesystem of every selected
AI-tier node.

Set the value only at `aiPlatform.scaleFactor`. It applies uniformly to all
model deployments; individual model deployments cannot be scaled separately.

| `scaleFactor` | System RAM | Available workload disk per selected AI-tier node | GPU | CPU |
|---:|---:|---:|---:|---:|
| `1` | 256 GiB | 1 TiB (1024 GiB) | 2 × NVIDIA RTX PRO 6000 Blackwell, 96 GB each | 64 allocatable vCPU |
| `2` | 512 GiB | 2 TiB (2048 GiB) | 4 × NVIDIA RTX PRO 6000 Blackwell, 96 GB each | 128 allocatable vCPU |

### Qualified installer and cluster compatibility

| Installer machine OS | Installation type | Qualified OpenShift node OS | OpenShift version |
|---|---|---|---|
| macOS 26.5.2 | Standard only | Red Hat Enterprise Linux CoreOS 9.6.20260407-0 (Plow) `amd64` | 4.21.x |
| RHEL 9.8 `amd64` | Standard and air-gapped | Red Hat Enterprise Linux CoreOS 9.6.20260407-0 (Plow) `amd64` | 4.21.x |
| RHEL 10.2 `amd64` | Standard and air-gapped | Red Hat Enterprise Linux CoreOS 9.6.20260407-0 (Plow) `amd64` | 4.21.x |

Air-gapped installation requires Linux because Red Hat `oc-mirror` v2 is
Linux-only. The installer machine is separate from the OpenShift nodes.

Required tools:

- OpenShift CLI (`oc`), logged in to the target cluster
- Mike Farah `yq` v4.48.1
- Helm v3+
- OpenSSL for Splunk credential and JWT signing-key generation and validation
- `curl`, `jq`, `base64`, GNU `timeout`, Python 3.8 or later, and `tar`
- MinIO client (`mc`) for MinIO, SeaweedFS, or generic S3-compatible storage
- AWS CLI only when using AWS S3 or automatic Amazon ECR authentication
- `oc-mirror` v2 for an air-gapped deployment

Install missing tools with the commands below. macOS is supported for standard
deployments only; air-gapped installation requires an `amd64` Linux installer
machine. The macOS commands require [Homebrew](https://brew.sh/).

| Tool | macOS | RHEL 9 or RHEL 10 (`amd64`) |
|---|---|---|
| OpenShift CLI (`oc`) | Download the OpenShift 4.21 macOS client for the Mac's architecture from **OpenShift web console → Help → Command Line Tools**. Extract it, then run `sudo install -m 0755 oc /usr/local/bin/oc`. | Download the OpenShift 4.21 Linux client from **OpenShift web console → Help → Command Line Tools**. Run `tar -xvf <downloaded-archive>` and `sudo install -m 0755 oc /usr/local/bin/oc`. |
| Helm v3 | Run `brew install helm@3`, then `export PATH="$(brew --prefix helm@3)/bin:$PATH"`. Add the export to the shell profile to make it persistent. | Run `curl -fsSL -o /tmp/get_helm.sh https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3`, inspect the script, then run `chmod 700 /tmp/get_helm.sh && sudo /tmp/get_helm.sh`. |
| Mike Farah `yq` v4.48.1 | Set `YQ_VERSION=v4.48.1` and `YQ_ARCH=arm64` for Apple Silicon or `YQ_ARCH=amd64` for Intel. Run `curl -fsSL "https://github.com/mikefarah/yq/releases/download/${YQ_VERSION}/yq_darwin_${YQ_ARCH}" -o /tmp/yq && sudo install -m 0755 /tmp/yq /usr/local/bin/yq`. Do not install `python-yq`. | Run `YQ_VERSION=v4.48.1; curl -fsSL "https://github.com/mikefarah/yq/releases/download/${YQ_VERSION}/yq_linux_amd64" -o /tmp/yq && sudo install -m 0755 /tmp/yq /usr/local/bin/yq`. |
| OpenSSL | Run `brew install openssl@3`, then `export PATH="$(brew --prefix openssl@3)/bin:$PATH"`. Add the export to the shell profile to make it persistent. | Run `sudo dnf install -y openssl`. |
| `curl`, `jq`, `base64`, `tar`, GNU `timeout`, and Python 3.8+ | Run `brew install jq coreutils python`. macOS already provides `curl`, `base64`, and `tar`. | Run `sudo dnf install -y curl jq coreutils python3 tar gzip`. `coreutils` provides `base64` and `timeout`. |

Install conditional tools only when the configuration requires them:

| Required when | Tool | macOS | RHEL 9 or RHEL 10 (`amd64`) |
|---|---|---|---|
| The object store is MinIO, SeaweedFS, or generic S3-compatible storage | MinIO Client (`mc`) | Run `brew install minio/stable/mc`. | Run `sudo curl -fsSL https://dl.min.io/client/mc/release/linux-amd64/mc -o /usr/local/bin/mc && sudo chmod 0755 /usr/local/bin/mc`. |
| The object store is AWS S3, or automatic Amazon ECR authentication is enabled | AWS CLI v2 | Follow the [AWS CLI macOS installer](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html). | Download with `curl -fsSL https://awscli.amazonaws.com/v2/install.sh -o /tmp/aws-cli-install.sh`, review the script, then run `sudo bash /tmp/aws-cli-install.sh --system`. |
| `cluster.airgap: true` | Red Hat `oc-mirror` v2 | Not supported; use a Linux installer machine. | Download the OpenShift 4.21 `oc-mirror` archive from the OpenShift download page, extract it, and run `sudo install -m 0755 oc-mirror /usr/local/bin/oc-mirror`. Confirm with `oc-mirror --v2 version --output=yaml`. |

Except for Mike Farah `yq` v4.48.1, exact client patch versions are not pinned.
The installer pins these platform dependencies:

| Dependency | Installer contract |
|---|---|
| OpenShift | 4.21.x |
| Node Feature Discovery Operator | `stable` channel |
| NVIDIA GPU Operator | `v26.3` channel |
| cert-manager | 1.13.0 |
| Local Path Provisioner | 0.0.26 |
| KubeRay Operator | 1.2.2 |
| OpenTelemetry Operator chart | 0.121.0 |
| Ray runtime | 2.56.0 |

### External services

Before installation, provide:

- Network access to the registries containing the images under `images.*`, or
  an internal registry containing their mirrors for an air-gapped cluster.
- An AWS S3, MinIO, SeaweedFS, or generic S3-compatible object store for model
  artifacts.
- Credentials for private registries and the object store.
- Access from the installer machine to Hugging Face when model staging is
  enabled and any required model is missing.

In a standard deployment, the cluster must reach the configured Operator
catalogs and image registries. OpenShift nodes do not need public internet
access only when all Operator and application content is mirrored to registries
reachable by the cluster and all models are in the configured object store.

### Network requirements

Allow these flows for the selected installation and integration path:

| Source | Destination | Purpose |
|---|---|---|
| Installer machine | OpenShift API endpoint, normally TCP 6443 | Install and verify resources |
| Installer machine | GitHub, Helm repositories, source registries, and Red Hat registries | Standard deployment or preparation of air-gap mirror content |
| Installer machine | Hugging Face | Download a required model that is missing when model staging is enabled |
| Installer machine and AI workloads | Object-store endpoint | Stage and read models and runtime state |
| OpenShift nodes | Configured image registries | Pull Operator and workload images |
| User browser and Splunk Enterprise | OpenShift router on TCP 80 | Reach the supported HTTP SAIA and SLIM Routes |
| SAIA and SLIM workloads | Bundled Splunk management service on TCP 8089 | Fetch signing keys and validate JWTs |
| Internal OpenTelemetry collectors | Bundled Splunk HEC service on TCP 8088 | Send internal telemetry |
| Splunk Enterprise, only when using Bring Your Own LLM | Customer OIDC token endpoint | Obtain a token for the configured model provider |
| SAIA v2, only when using Bring Your Own LLM | Customer-managed model endpoint | Run inference with the configured provider |

The Splunk instance and the user's browser must each be able to resolve and
reach the appropriate Route. A laptop VPN does not provide connectivity for an
external Splunk server or for workloads running inside OpenShift.

The supported SAIA and SLIM exposure uses HTTP on TCP 80. HTTPS Route TLS and
workload mTLS are not configured or qualified by this installation workflow.

### External content dependencies

Standard deployment and air-gap preparation use these external sources:

| Consumer | Source | Content |
|---|---|---|
| Installer machine | `github.com` and `raw.githubusercontent.com` | cert-manager and Local Path Provisioner manifests |
| Installer machine | `open-telemetry.github.io` and `ray-project.github.io` | OpenTelemetry and KubeRay Helm charts |
| Installer machine | `huggingface.co` | Model weights, only when model staging is enabled and a required model is missing |
| Installer machine or `oc-mirror` | Red Hat, certified Operator, and public image registries | Operator catalogs, operands, Driver Toolkit, and installer-owned images |
| OpenShift nodes | Registries referenced by cluster mirror policy and `images.*` | Operator and workload images at pod scheduling time |

In air-gap mode, the installer machine must reach both the public sources and
the internal registry while preparing and importing mirror content. OpenShift
nodes then pull from the internal mirrors. GPU workers do not download host
drivers directly; the NVIDIA GPU Operator and OpenShift Driver Toolkit consume
the mirrored cluster content.

## Prepare the configuration

Work from `tools/ai-tier-cluster-setup` and create an environment-specific copy of the
template:

```bash
cd <path-to-clone>/splunk-ai-operator/tools/ai-tier-cluster-setup
cp openshift-cluster-config.yaml my-openshift-cluster-config.yaml
export CONFIG_FILE="$PWD/my-openshift-cluster-config.yaml"
```

Edit the copy and set, at minimum:

- `openshift.nodes` to the AI-tier worker node names when using the `manual`
  labeling strategy
- confirm the `images.*` release references; replace them and configure
  registry authentication when using a private registry or mirror
- `storage.objectStore` endpoint, bucket, type, and credentials
- `storage.modelStaging.enabled` for the intended model workflow
- `ecr.enabled: false` when the image registry is not Amazon ECR

> [!WARNING]
> Do not commit registry or object-store credentials. Relative paths under
> `files` are resolved from the configuration file, so keep the copy in
> `tools/ai-tier-cluster-setup` or use absolute manifest paths.

Validate cluster access before installation:

```bash
export KUBECONFIG="$HOME/.kube/openshift"  # omit if oc is already configured
oc whoami
oc whoami --show-server
oc auth can-i '*' '*' --all-namespaces     # must print yes
```

Choose the deployment mode before running the installer:

| Mode | Configuration | Installer host | Cluster content source |
|---|---|---|---|
| Standard (internet-connected) | `cluster.airgap: false` | macOS or Linux | Configured Operator catalogs and image registries |
| Air-gapped | `cluster.airgap: true` | Linux with `oc-mirror` v2 | Internal registry and object store only |

## Configuration reference

### Cluster and OpenShift

| Setting | Meaning |
|---|---|
| `cluster.airgap` | `false` for a standard deployment; `true` for an air-gapped deployment |
| `kubernetes.namespace` | Dedicated AI POD workload namespace; default `ai-platform` |
| `openshift.requiredVersion` | Qualified OpenShift minor; must be `4.21` |
| `openshift.grantPrivilegedSCC` | Control namespace-wide grants for AI workloads and the Splunk AI Operator; set to `false` only when a cluster administrator has already pre-granted the required SCC access; component-specific grants remain automatic |
| `openshift.nodeLabelStrategy` | `manual` labels listed nodes; `auto` labels all workers |
| `openshift.nodes` | AI-tier nodes used by the `manual` strategy |
| `openshift.ingressDomain` | Optional ingress-domain override |
| `openshift.routes.<feature>.enabled` | Manage the HTTP SAIA or SLIM Route. Set `false` to remove an installer-managed Route on the next run. |
| `openshift.routes.<feature>.host` | Optional HTTP Route hostname override |

CPU and GPU workloads share the AI-tier pool. GPU workers are selected by their
`nvidia.com/gpu` resource request; there is no separate CPU/GPU scheduling mode
in this installer.

### Storage and object store

| Setting | Default | Purpose |
|---|---|---|
| `storage.storageClass` | `local-path` | StorageClass used for workload PVCs |
| `storage.vectorDbSize` | `50Gi` | Requested Weaviate PVC size |
| `storage.minimumDiskSpace.aiTierNode` | `1024` | Minimum available container-storage GiB on every selected AI-tier node at `scaleFactor: 1`; multiplied by the scale factor |
| `storage.modelStaging.enabled` | `true` | Stage only missing or changed models; `false` skips staging and performs a pre-check only for air-gapped installs |
| `storage.objectStore.type` | `seaweedfs` in the template | `aws`, `minio`, `seaweedfs`, or `s3compat` |
| `storage.objectStore.bucket` | `ai-platform-bucket` | Bucket used for model artifacts and runtime state |
| `storage.objectStore.endpoint` | none | Required for MinIO, SeaweedFS, and generic S3-compatible storage |
| `storage.objectStore.region` | ECR region when omitted | AWS S3 region; set it explicitly when S3 and ECR use different regions |
| `storage.objectStore.auth.rootUser` | none | Object-store access key |
| `storage.objectStore.auth.rootPassword` | none | Object-store secret key |

```yaml
storage:
  objectStore:
    type: "minio"       # aws | minio | seaweedfs | s3compat
    bucket: "ai-platform-bucket"
    endpoint: "http://object-store.example.com:9000"
    auth:
      rootUser: "<access-key>"
      rootPassword: "<secret-key>"
```

`endpoint` is required for MinIO, SeaweedFS, and `s3compat`. AWS S3 uses
`storage.objectStore.region`; AWS CLI is required. Temporary AWS STS access
keys are not supported because the generated secret has no session-token
field.

The installer does not deploy the object store. The bucket contains staged
models under `model_artifacts/` and `staging_state/`, and SAIA creates runtime
state such as `conversations/`, `config/`, and `storage_queue/`. Treat the
bucket as persistent application data and do not delete those runtime paths
during a reinstall.

Before installation, validate that the configured credentials can access the
selected bucket with the required read and write permissions. Preflight does
not verify bucket authorization or bucket-level permissions.

The installer ships no default object-store credentials. `rootUser` and
`rootPassword` must be unique values created for your object store. `validate`,
`install` (including air-gapped installs), and `stage-artifacts` stop before any
cluster change when:

| Condition | `install` / `stage-artifacts` message | `validate` message |
|---|---|---|
| A value is empty | `storage.objectStore.auth.rootUser and rootPassword are required` | `storage.objectStore.auth.rootUser is not set` (or `rootPassword`) |
| A value is still template text (`<...>` or `CHANGEME`) | `objectStore.auth still contains template placeholders (e.g. <...> or CHANGEME)` | `storage.objectStore.auth.rootUser is not set` (or `rootPassword`) |
| The secret key is `minioadmin` or `seaweedfs` in any letter case, regardless of the access key | `objectStore.auth uses factory-default credentials or a predictable secret (secret key minioadmin or seaweedfs, case-insensitive)` | same |

A familiar access-key identifier such as `minioadmin` or `seaweedfs` is accepted
with a unique secret. Both known predictable secrets are rejected regardless of
the identifier. `seaweedfs` is rejected as a predictable secret, not
identified as a SeaweedFS vendor default. This check does not replace choosing
a strong, unpredictable secret and configuring it on the object store.
When run directly, `upload_to_minio.sh` and `upload_to_seaweedfs_upload_only.sh`
require `OBJECT_STORE_ACCESS_KEY` and `OBJECT_STORE_SECRET_KEY` and also reject
both predictable secrets, case-insensitively.

### Splunk issuers

`splunk.enabled` controls the bundled Splunk Enterprise deployment. It is
opt-in, as in the k0s installer: only `true` installs the Splunk Operator and
Splunk Standalone. An omitted key, `false`, or any other value skips them. The
Splunk AI Operator and the AI platform still deploy. Existing configurations
that omit the key must add `splunk.enabled: true` to keep bundled Splunk.

When bundled Splunk is enabled, the installer adds its primary short management
service URL to `SPLUNK_ISSUERS`. Values under `splunk.trustedIssuers` are
additional accepted management/JWT issuer URLs; use them when a client token
contains a different, valid service URL such as the namespace-qualified service
name.

For an existing externally managed Splunk deployment without bundled Splunk,
configure:

```yaml
splunk:
  enabled: false
  trustedIssuers:
    - "https://splunk.example.com:8089"
```

Use the exact management/JWKS issuer from the external Splunk instance, and
allow that instance and the user's browser to reach the required SAIA and SLIM
Routes. This integration is JWT-only; no external HEC endpoint or HEC token is
required. With `enabled: false`, the AIPlatform contains only the configured
trusted issuers in `splunkConfiguration`. If no issuers are supplied, that block
is omitted. Splunk images and the Splunk Operator manifest are not required
when bundled Splunk is disabled.

Setting `enabled: false` on a later install skips bundled deployment; it does
not remove an existing Splunk installation.

### AI Platform

| Setting | Meaning |
|---|---|
| `aiPlatform.name` | AIPlatform custom-resource name |
| `aiPlatform.defaultAcceleratorType` | Must be `RTX_PRO_6000_BLACKWELL` |
| `aiPlatform.scaleFactor` | Integer capacity multiplier, minimum 1 |
| `aiPlatform.features` | Enabled feature services: SAIA and SLIM |
| `aiPlatform.serviceTemplate.type` | Backing Service type; normally `ClusterIP` on OpenShift |

Keep the feature Services as `ClusterIP` when Routes provide external access.
`NodePort` and `LoadBalancer` remain explicit alternatives, but they are not
needed for the standard OpenShift design.

Reducing `scaleFactor` resizes workloads and causes temporary service downtime.
Downscale during a maintenance window.

### Operators

| Setting | Default | Purpose |
|---|---|---|
| `operators.nfd.catalogSource` | `redhat-operators` | Standard-deployment CatalogSource for the Node Feature Discovery Operator |
| `operators.gpu.catalogSource` | `certified-operators` | Standard-deployment CatalogSource for the NVIDIA GPU Operator |
| `operators.ray.modelVersion` | `v0.3.14-36-g1549f5a` | Ray Serve application-package version expected in object storage |
| `operators.ray.rayVersion` | `2.56.0` | Ray runtime version; it must match the Ray head and worker images |

In air-gap mode, the installer mirrors the required Operator catalogs and uses
the generated internal CatalogSources. KubeRay Operator version 1.2.2 is pinned
by `openshift_with_stack.sh`; it is not selected by `modelVersion` or
`rayVersion`.

### Manifest paths

```yaml
files:
  aiPlatform: "./artifacts.yaml"
  splunkOperator: "./splunk-operator-cluster.yaml"
```

Relative paths are resolved from the directory containing `CONFIG_FILE`.

## Image pull secrets and registry access

`images.registry` is prepended unless the installer recognizes the image as a
fully qualified reference. The supported qualified form starts with a domain
name containing a dot or an IPv4 address, optionally includes a port, and has a
tag, for example `docker.io/splunk/app:v1` or
`10.0.0.1:5000/splunk/app:v1`. Registry names without a dot, `localhost`, and
tagless references are treated as short names and are prefixed when
`images.registry` is set. Use the supported tagged form for predictable image
resolution, and replace public paths with their internal paths for an
air-gapped deployment.

| Setting | Release default | Purpose |
|---|---|---|
| `images.registry` | empty | Optional registry prefix for short image names |
| `images.registryInsecure` | `true` | Enables plain-HTTP pulls from `images.registry`. Set `false` for Amazon ECR, Docker Hub, Harbor, or another trusted HTTPS registry. |
| `images.verifySignatures` | `true` | Applies one `ClusterImagePolicy` for each Splunk AI Pod image (operator, Ray, SAIA, SLIM). OpenShift then runs only images with a valid Splunk release signature. Set `false` only for unsigned test builds. |
| `images.operator.image` | `docker.io/splunk/splunk-ai-operator:v1.0.1` | Splunk AI Operator |
| `images.ray.headImage` | `docker.io/splunk/ai-tier-ray-head:v1.0.1` | Ray head runtime |
| `images.ray.workerImage` | `docker.io/splunk/ai-tier-ray-worker:v1.0.1` | Ray GPU worker runtime |
| `images.weaviate.image` | `docker.io/semitechnologies/weaviate:stable-v1.28-007846a` | Weaviate vector database |
| `images.saia.apiImage` | `docker.io/splunk/ai-tier-saia-api:v1.0.1` | SAIA API v1 |
| `images.saia.apiV2Image` | `docker.io/splunk/ai-tier-saia-api-v2:v1.0.1` | SAIA API v2 |
| `images.saia.dataLoaderImage` | `docker.io/splunk/ai-tier-saia-data-loader:v1.0.1` | SAIA post-install data loader |
| `images.slim.apiImage` | `docker.io/splunk/ai-tier-slim-service:v1.0.1` | SLIM API used by AITK |
| `images.splunk.image` | `docker.io/splunk/splunk:10.2-rhel9` | Bundled Splunk Enterprise; used only when `splunk.enabled: true` |
| `images.splunk.operatorImage` | `docker.io/splunk/splunk-operator:3.0.0` | Splunk Operator; used only when `splunk.enabled: true` |
| `images.fluentBit.image` | `docker.io/fluent/fluent-bit:1.9.6` | Fluent Bit sidecar |
| `images.otelCollector.image` | `docker.io/otel/opentelemetry-collector-contrib:0.122.1` | OpenTelemetry Collector |
| `images.nginx.image` | `docker.io/library/nginx:1.27-alpine` | SAIA reverse proxy |

The application `v1.0.1` tags may be mutable, and workloads use
`imagePullPolicy: IfNotPresent`. For a controlled refresh, use a new immutable
tag or image digest instead of reusing a changed tag.

These references are the platform-side container set documented for this AI
POD release. Splunk Enterprise and the Splunk AI Assistant and Splunk AI
Toolkit packages are versioned separately; use the matching versions listed in
[Splunk integration and authentication](#splunk-integration-and-authentication).

For Amazon ECR, enable:

```yaml
ecr:
  enabled: true
  account: "<aws-account-id>"
  region: "<aws-region>"
```

The installer runs `aws ecr get-login-password` and creates pull secrets in
the required namespaces during installation. This happens after air-gap mirror
import, so an air-gapped ECR destination also requires the mirror
authentication described under [Registry authentication for
mirroring](#registry-authentication-for-mirroring). Amazon ECR tokens expire
after 12 hours; customers using ECR should handle credential refresh for
long-running clusters.

For another private registry, disable ECR and configure only the matching
`imagePullSecrets` block. Each enabled block is independent. The installer
creates its secret in `ai-platform` and `splunk-ai-operator-system`, then
attaches it to the relevant service accounts. It also configures
`splunk-operator` when bundled Splunk is enabled.

```yaml
ecr:
  enabled: false

imagePullSecrets:
  autoCreateECR: false

  dockerHub:
    enabled: false
    username: "<docker-hub-user>"
    password: "<docker-hub-access-token>"
    email: "<optional-email>"

  gcr:
    enabled: false
    jsonKey: |
      {"type": "service_account"}

  acr:
    enabled: false
    registry: "<registry-name>.azurecr.io"
    username: "<service-principal-or-registry-user>"
    password: "<password>"

  custom:
    enabled: true
    name: "custom-registry-secret"
    server: "registry.example.com"
    username: "<username>"
    password: "<access-token>"
    email: "<optional-email>"
```

`imagePullSecrets.autoCreateECR: true` also enables ECR secret creation, but
the public configuration template uses `ecr.enabled`. A block is skipped with
a warning when required credentials are absent. A public registry that does
not require authentication needs no pull-secret block.

## Installation flow

`openshift_with_stack.sh install` performs these phases in order:

1. **Air-gap preparation, when enabled** — mirror the required OpenShift
   installation dependencies into the internal registry and apply the generated
   mirror resources.
2. **Configuration** — load and validate settings, resolve images, accelerator,
   model staging, and print the installation plan.
3. **Preflight** — validate client tools, cluster-admin access, OpenShift and
   node compatibility, storage, object-store configuration, registry access, and
   air-gap prerequisites.
4. **Model staging** — upload missing or changed models when enabled. An
   air-gapped install with staging disabled verifies the required completion
   markers.
5. **Infrastructure** — install Node Feature Discovery and NVIDIA GPU
   Operators, label nodes, install Local Path Provisioner, and apply the SELinux
   relabeling required for local volumes.
6. **Operators** — install cert-manager, OpenTelemetry Operator, KubeRay
   Operator, registry pull secrets, and Splunk AI Operator. Install Splunk
   Operator when bundled Splunk is enabled.
7. **AI Platform stack** — create the optional bundled Splunk Standalone and
   the AIPlatform resource, normalize feature Services, and create the enabled
   HTTP Routes.
8. **Readiness and summary** — wait for platform resources and pods to become
   ready, then print the SAIA and SLIM endpoints.

## Installer command reference

| Command | Purpose |
|---|---|
| `./openshift_with_stack.sh validate` | Validate the configuration without changing the cluster |
| `./openshift_with_stack.sh install` | Install or reconcile the complete platform |
| `./openshift_with_stack.sh install --silent` | Install non-interactively using configuration values |
| `./openshift_with_stack.sh verify-pods` | Check platform resources and pod health; collect diagnostics on failure |
| `./openshift_with_stack.sh diagnose` | Create a compressed support bundle |
| `./openshift_with_stack.sh stage-artifacts` | Stage model artifacts without installing the platform |
| `./openshift_with_stack.sh clean-all` | Remove installer-owned platform resources while preserving the OpenShift cluster |

The default command is `install` when no subcommand is supplied. Set
`CONFIG_FILE` for every command so the installer uses the intended namespace,
resource names, and object-store settings.

## Standard deployment (internet-connected)

Set `cluster.airgap: false`, then run:

```bash
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh validate
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh install
```

The install command performs preflight checks, stages missing models when
enabled, installs the platform, waits for readiness, and prints the SAIA and
SLIM URLs. A separate `stage-artifacts` run is not required.

For unattended installation:

```bash
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh install --silent
```

## Air-gapped deployment

This mode supports an OpenShift cluster without public internet access. Set:

```yaml
cluster:
  airgap: true
```

Run the same command from a Linux installer machine:

```bash
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh validate
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh install
```

### Content mirrored by the installer

The installer uses `oc-mirror` to pull its OpenShift-specific dependencies from
their source registries and mirror them into `images.registry`. It then applies
the generated mirror policies and CatalogSource resources and continues the
installation. It mirrors:

- Node Feature Discovery and NVIDIA GPU Operator catalogs and operand images
- the OpenShift Driver Toolkit image when it is not already in the cluster's
  release mirror
- cert-manager, Local Path Provisioner, KubeRay, and OpenTelemetry images
- installer helper images

### Content provided by the customer

The customer must provide separately:

- every application image used by the selected deployment in the internal
  registry; `images.splunk.*` is excluded when `splunk.enabled: false`
- for each Splunk AI Pod image, when `images.verifySignatures` is `true`: the
  signature tag `sha256-<digest>.sig` in the same internal repository, with the
  digest unchanged. OpenShift verifies the manifest that each node pulls, so for
  a multi-platform image copy all platforms and the signature tag of each
  platform manifest
- object-store and registry credentials
- model weights, unless the installer machine can download missing models

### Registry authentication for mirroring

`oc-mirror` must authenticate to both its source registries and
`images.registry` before workload pull secrets are created. The unified
installer combines the cluster pull secret with `imagePullSecrets.custom` for
this step.

When `images.registry` is Amazon ECR, `ecr.enabled: true` is not sufficient for
the earlier mirror import; it creates pod pull secrets later in the install.
Also provide ECR destination credentials through one of these methods:

- configure `imagePullSecrets.custom` with the ECR server, username `AWS`, and
  a current ECR authorization token
- add ECR credentials to the cluster pull secret
- provide a complete Docker-compatible auth file through `REGISTRY_AUTH_FILE`
  or `AIRGAP_REGISTRY_AUTH_FILE`; it must cover the source and destination
  registries

### Installer host requirements

> [!IMPORTANT]
> The installer host must be Linux and have `oc-mirror` v2. Provide temporary
> free space for mirror content and working files. There is no fixed minimum:
> actual usage depends on the selected catalog content and versions.

During preparation, the host must reach the target OpenShift API, public source
registries, the internal registry, and the object store. If model staging is
enabled, it must also reach Hugging Face when a model is missing.

The cluster nodes do not need public internet access. They must reach the
internal registry and object store.

`images.registryInsecure` defaults to `true` for a plain-HTTP internal
registry. When `images.registry` is set, `true` adds its host to OpenShift's
`insecureRegistries`, permits plain-HTTP pulls, and passes
`--dest-tls-verify=false` to the air-gap `oc-mirror` import. Set it explicitly
to `false` for Amazon ECR, Docker Hub, Harbor, or another HTTPS registry with a
certificate trusted by the installer host and OpenShift nodes. Setting it to
`true` for an HTTPS registry skips destination certificate verification.

## Upgrade on the minimum two-GPU deployment

KubeRay normally starts the replacement model-serving cluster while the active
cluster still serves inference. Upgrades that replace the cluster need enough
spare GPUs to schedule the replacement worker. On a minimum deployment, the
active worker can occupy both GPUs on the only eligible node.

Schedule a maintenance window for a two-GPU deployment with no spare capacity.
From `tools/ai-tier-cluster-setup`, use the existing deployment configuration
and object store with the target release's operator image.
Set the opt-in for this installer invocation.

```bash
ALLOW_RAY_UPGRADE_DOWNTIME=true CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh install
```

The installer waits until KubeRay creates a separate replacement RayCluster
for the deployment and OpenShift reports that a replacement worker cannot
schedule because of insufficient NVIDIA GPUs. It then logs and suspends the
active RayCluster to free those GPUs. Inference pauses while the replacement
worker starts. The AIPlatform, RayService, configured Routes, and object store
stay in place during the handoff. A fresh installation has no active
RayCluster to suspend.

The installer waits for KubeRay to promote the replacement and clear pending
status, and checks that the active Ray head has the release's telemetry
settings. This includes deployments using the default SAIA workload.

If the handoff stalls, the old RayCluster stays suspended. Check the named
RayClusters and replacement worker events in the AIPlatform namespace. Resolve
the reported condition and rerun the same install command to check the
handoff again.

```bash
oc get rayservice,raycluster,pods -n "$AI_NAMESPACE"
oc describe pod "<replacement-worker-pod>" -n "$AI_NAMESPACE"
```

To resume the previous cluster during recovery, confirm the RayService still
reports it as active and that the replacement workers have left enough GPUs
available. Clear the suspension on that active RayCluster.

```bash
oc patch raycluster "<previous-active-cluster>" -n "$AI_NAMESPACE" \
  --type=merge -p '{"spec":{"suspend":false}}'
```

## Model staging

The RTX Pro 6000 Blackwell profile uses
[`tools/artifacts_download_upload_scripts/model_artifacts_configs_quantized.yaml`](../../tools/artifacts_download_upload_scripts/model_artifacts_configs_quantized.yaml),
including the quantized Gemma model. When a missing artifact in the selected
profile is marked as gated, configure `hf-username` and `hf-token` in the local
working-tree copy of that profile. The credentials are not required for
non-gated artifacts or artifacts already present with matching completion
markers. Do not commit credentials to source control.

`storage.modelStaging.enabled` controls the workflow:

- `true`: check completion markers and download/upload only missing or changed
  models from the installer machine
- `false`: do not download models; air-gapped installs verify every required
  completion marker before platform installation, while standard installs skip
  this pre-check and can fail later if required artifacts are missing

The cluster nodes do not download models from Hugging Face. Ray workers read
the staged artifacts from the object store.

AWS S3, MinIO, SeaweedFS, and generic S3-compatible stores are supported. Run
staging separately only when needed:

```bash
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh stage-artifacts
```

Set `SKIP_IF_STAGED=0` to force a fresh download and upload.

The current quantized model manifest contains:

| Artifact ID | Source |
|---|---|
| `all-minilm-l6-v2` | `sentence-transformers/all-MiniLM-L6-v2` |
| `cross-encoder` | `cross-encoder/ms-marco-MiniLM-L-6-v2` |
| `e5-language-classifier` | `Mike0307/multilingual-e5-language-detection` |
| `fm_timeseries` | `cisco-ai/cisco-time-series-model-1.0` |
| `gpt-oss-20b` | `openai/gpt-oss-20b` |
| `mbart-translator` | `facebook/mbart-large-50-many-to-many-mmt` |
| `gemma-4-31b-it-qat-w4a16-ct` | `google/gemma-4-31B-it-qat-w4a16-ct` |
| `pii-classifier` | `StanfordAIMI/stanford-deidentifier-base` |
| `uae-large` | `WhereIsAI/UAE-Large-V1` |
| `xlm-roberta-language-classifier` | `papluca/xlm-roberta-base-language-detection` |

The uploader selected by object-store type is `upload_to_s3.sh` for AWS,
`upload_to_minio.sh` for MinIO and generic S3-compatible stores, and
`upload_to_seaweedfs_upload_only.sh` for SeaweedFS. Artifacts are stored below
`model_artifacts/<artifact-id>/`; the corresponding
`staging_state/<artifact-id>/.staging_complete` marker makes reruns skip an
artifact that is already current.

## Verify and access the deployment

### Check platform health

Check the custom resources and pods:

```bash
oc get aiplatform,aiservice,raycluster,rayservice -n ai-platform
oc get pods -n ai-platform
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh verify-pods
```

Use these commands when observing a deployment in progress:

```bash
oc get raycluster,rayservice -n ai-platform -w
oc logs -n splunk-ai-operator-system \
  -l control-plane=controller-manager -f
```

A healthy deployment has current-generation `Ready=True` conditions on the
AIPlatform and enabled AIServices, ready Ray resources, no failed or pending
platform pods, and completed post-install Jobs. If `verify-pods` finds an unhealthy
resource, it runs `diagnose` automatically unless `AUTO_DIAGNOSE=false`.

### Use the service endpoints

The default external endpoints are:

```text
SAIA: http://saia.<ingress-domain>
SLIM: http://slim.<ingress-domain>/tenant/slim-api/v1alpha1
```

Use the SAIA URL in the Splunk AI Assistant app and the full SLIM URL in Splunk
AI Toolkit. Both the installer-deployed Splunk Standalone and an externally
managed Splunk Enterprise deployment use these published Routes. The user's
browser must reach the SAIA Route, and the Splunk instance must reach the SLIM
Route.

List the Routes:

This command requires both `openshift.routes.saia.enabled: true` and
`openshift.routes.slim.enabled: true` in the configuration.

```bash
oc get route saia slim -n ai-platform
```

The installer supports and qualifies HTTP Routes only. HTTPS Route TLS and
workload mTLS are not configured or supported by this deployment workflow. Use
the HTTP URLs printed by the installer.

If the SAIA Route is disabled, the documented browser-based Splunk AI Assistant
connection is unavailable. If the SLIM Route is disabled, Splunk AI Toolkit
cannot use the documented SLIM endpoint.

### Open the Ray dashboard

To open the Ray dashboard locally:

```bash
oc port-forward -n ai-platform svc/openshift-ai-platform-head-svc 8265:8265
```

Then open `http://localhost:8265`. Replace `openshift-ai-platform` if
`aiPlatform.name` was changed.

## Splunk integration and authentication

Use this Splunk-side version set with this release:

| Component | Version |
|---|---|
| Splunk Enterprise | 10.2 |
| Splunk AI Assistant | 2.3.2 |
| Splunk AI Toolkit | 6.1.0 |

AI POD supports two Splunk integration choices: a bundled Splunk Standalone or
an existing externally managed Splunk Enterprise deployment. Bundled Splunk is
opt-in: set `splunk.enabled: true` to install it. For external Splunk only, omit
the key or set `splunk.enabled: false`, list
its JWT issuer under `splunk.trustedIssuers`, and ensure that both Splunk and
the user's browser can reach the required Routes. See [Splunk
issuers](#splunk-issuers) for the configuration example.

### JWT signing key (bundled Splunk)

The installer creates a unique RSA signing key and passphrase for each
installation in the Secret `<splunk.standaloneName>-jwt-signing` (keys
`signer.pem` and `passphrase`) and mounts it into Splunk at `/mnt/jwt-signing`.
Splunk signs the JWTs that SAIA and SLIM verify with this key; Splunk's built-in
`server.pem` is no longer used for signing. After Splunk is ready, the installer
issues a fresh JWT and verifies it against the certificate in this Secret.

- Back up the Secret with your other cluster secrets:
  `oc extract secret/<name>-jwt-signing -n <namespace> --to=jwt-signing-backup`
  (writes `signer.pem` and `passphrase`; keep the directory protected).
- On every run, an existing Secret is reused only after its contents are
  validated: both keys present, the passphrase decrypts the RSA key, the key
  matches the certificate, the certificate has not expired, and a test signature
  verifies. Otherwise the install stops with the reason.
- If the Secret is lost on an installation that already uses it, the installer
  stops and asks you to restore it:
  `oc create secret generic <name>-jwt-signing -n <namespace> --from-file=jwt-signing-backup/`.
- To replace the key, re-run with `ROTATE_JWT_SIGNER=true`. Splunk restarts with
  the new key; previously issued tokens stop validating, so users sign in again.
  Set the flag for that one run only: if the run is interrupted, re-run without
  it and the installer keeps the new key and still completes the Splunk restart.
- `clean-all` removes this Secret together with the installation.

### Open bundled Splunk Web

With `splunk.enabled: true`, read the configured names, retrieve the generated
admin password, and forward Splunk Web to the installer machine:

```bash
NAMESPACE="$(yq eval '.kubernetes.namespace // "ai-platform"' "$CONFIG_FILE")"
STANDALONE_NAME="$(yq eval '.splunk.standaloneName // "splunk-standalone"' "$CONFIG_FILE")"
SPLUNK_SECRET="splunk-${STANDALONE_NAME}-standalone-secret-v1"
SPLUNK_SERVICE="splunk-${STANDALONE_NAME}-standalone-service"

oc get secret "$SPLUNK_SECRET" -n "$NAMESPACE" \
  -o jsonpath='{.data.password}' | base64 --decode && echo
oc port-forward -n "$NAMESPACE" "svc/$SPLUNK_SERVICE" 18001:8000
```

Keep the port-forward running and open `http://localhost:18001`. Log in as
`admin` with the password printed above.

### Password policy (bundled Splunk)

AI POD services have no local user passwords. Requests
are authenticated with JWTs issued by Splunk, and the object store, image
registry, and OpenShift logins are managed in the customer's own systems. The
only local user accounts are those of the bundled Splunk Standalone, and their
password policy is Splunk Enterprise's native policy.

Set the policy in Splunk Web under **Settings > Password Management**, or in the
`[splunk_auth]` stanza of `authentication.conf`. For each setting's allowed
values and default, see the `authentication.conf` reference in the Splunk
Enterprise documentation for the version listed in the
[version set](#splunk-integration-and-authentication) above. The settings that
cover password complexity, expiration, and reuse are:

| Area | Settings |
|---|---|
| Complexity | `minPasswordLength`, `minPasswordUppercase`, `minPasswordLowercase`, `minPasswordDigit`, `minPasswordSpecial` |
| Expiration | `expireUserAccounts`, `expirePasswordDays`, `expireAlertDays` |
| Reuse | `enablePasswordHistory`, `passwordHistoryCount` |

Example of a customer-selected policy. These values are an illustration, not
product defaults; choose values that match your organization's policy:

```ini
[splunk_auth]
minPasswordLength = 12
minPasswordUppercase = 1
minPasswordLowercase = 1
minPasswordDigit = 1
minPasswordSpecial = 1
enablePasswordHistory = true
passwordHistoryCount = 12
```

- The only `[splunk_auth]` setting the installer writes is
  `verboseLoginFailMsg = false`, so that failed logins show a generic message.
  A new installation applies it during provisioning; an existing installation
  applies it the next time the Splunk container starts and runs provisioning.
  Updating the `splunk-defaults` ConfigMap or restarting only the Splunk process
  doesn't apply it. The installer preserves your other password-policy settings.
  Policy settings are stored on the Splunk `etc` volume; check them after
  upgrading Splunk.
- On a new installation, the installer generates the `admin` password, the
  Splunk internal secrets (`pass4SymmKey`, `idxc_secret`, `shc_secret`), and the
  HEC token with a cryptographic random generator, and stores them in
  `splunk-<namespace>-secret` before Splunk is created. The `admin` password and
  internal secrets are 32 characters from `[A-Za-z0-9]` (about 190 bits); the
  HEC token has 128 random bits. If that Secret already exists, for example from
  an earlier installation or because you created it, its values are kept.
  Installations created before this change keep the values the Splunk Operator
  generated; rotate them as described in the password management guide below.
- The Splunk Operator uses the `admin` account to manage Splunk. Change the
  `admin` password only through the `password` key of the
  `splunk-<namespace>-secret` Secret, never through Splunk Web or the CLI. See
  the Splunk Operator
  [password management](https://github.com/splunk/splunk-operator/blob/main/docs/PasswordManagement.md)
  guide for your operator version. A new value set in the Secret must also
  satisfy your password policy and history.
- The generated `admin` password contains only letters and digits. If your
  policy requires special characters and you enable `forceWeakPasswordChange`,
  first set a compliant `admin` password through the Secret.
- Accounts with the `never_expire` or `never_lockout` capability are exempt from
  password expiration or account lockout, respectively. The `admin` role has
  both by default, so this includes the `admin` account and any user assigned
  that role. Keep both capabilities on the operator-managed `admin` account so
  the operator can continue to manage Splunk. Before enabling
  `forceWeakPasswordChange`, verify that the `admin` password meets the policy.
- The installer doesn't expose Splunk Web or the management port 8089 outside
  the cluster. If you expose either, put it behind a proxy that limits login
  attempts per source address, because Splunk's lockout is counted per account.

### Install and configure Splunk AI Assistant

Use Splunk Enterprise 10.2 and install
[Splunk AI Assistant](https://splunkbase.splunk.com/app/7245) version 2.3.2
(`Splunk_AI_Assistant_Cloud.tgz`):

Before configuring the app, retrieve the Splunk AI Assistant Route. This
procedure requires `openshift.routes.saia.enabled: true`.

```bash
oc get route saia \
  -n "$(yq eval '.kubernetes.namespace // "ai-platform"' "$CONFIG_FILE")" \
  -o jsonpath='http://{.spec.host}{"\n"}'
```

1. In Splunk Web, go to **Apps → Manage Apps → Install app from file**.
2. Upload `Splunk_AI_Assistant_Cloud.tgz` and restart Splunk if prompted.
3. Open **Splunk AI Assistant** to start the onboarding wizard. On **Getting
   started**, select **AI Tier** and click **Next**.
4. On **Configure SOK and Splunk AI Assistant**, under **Enter Splunk AI
   Assistant Service Details**, paste the full HTTP URL printed by the
   preceding command, for example `http://saia.<ingress-domain>`, into
   **Splunk AI Assistant Service URL**. Click **Complete Setup**.
5. Send a prompt and confirm that the app returns a model response.

The user's browser calls the configured Splunk AI Assistant Route directly. The
HTTP Route must therefore be resolvable and reachable from the browser, not
only from Splunk. Do not change the configured URL to `https://`; HTTPS is not
supported by this installation workflow.

### Install and configure Splunk AI Toolkit

Install the Python for Scientific Computing app first, then install
[Splunk AI Toolkit](https://splunkbase.splunk.com/app/2890) version 6.1.0
(`Splunk_ML_Toolkit.tgz`) through **Manage Apps**. Restart Splunk if
prompted.

AITK uses SLIM, not SAIA. In **Splunk AI Toolkit → Connections**, select
**+ Connection → Endpoint → Splunk AI Tier** and save an endpoint that includes
the complete API path:

```text
http://<slim-host>/tenant/slim-api/v1alpha1
```

For both the installer-deployed Splunk Standalone and an externally managed
Splunk Enterprise deployment, this procedure requires
`openshift.routes.slim.enabled: true`. Use the SLIM Route printed by the
installer:

```text
http://slim.<ingress-domain>/tenant/slim-api/v1alpha1
```

Saving the endpoint validates its format but is not a complete connectivity
test. Confirm that models appear when creating an LLM connection. To use the
`ai` command, also create **+ Connection → LLM → Splunk AI Tier LLM**, select a
model, and save the named connection.

Run these searches as end-to-end smoke tests. Replace `<connection-name>` with
the LLM connection created above:

```text
| inputlookup internet_traffic.csv
| head 2000
| apply CDTSM bits_transferred forecast_k=128
```

```text
| makeresults
| eval text="Fifteen failed logins were detected from one host within two minutes."
| ai connection="<connection-name>" prompt="Summarize this security event in one concise sentence: {text}"
| table text ai_result_1
```

Forecast values from `apply CDTSM` and a non-empty `ai_result_1` confirm the
Splunk → SLIM → model path.

### Bring Your Own LLM

Bring Your Own LLM is an optional post-deployment Splunk application feature.
AITK can share a customer-managed LLM connection with Splunk AI Assistant. It
does not change the OpenShift installation or the SAIA and SLIM endpoints.

1. In **Splunk AI Toolkit → Connections**, create an **LLM → Custom provider**
   connection.
2. Select **OpenID Connect (OIDC)** and enter the Token URL, Client ID, Client
   Secret, scope, model endpoint, and model settings. API-key connections
   cannot be shared with Splunk AI Assistant.
3. Under **Connect to services**, select **Splunk AI Assistant App**, accept the
   warning and consent, and save the connection.
4. In **Splunk AI Assistant → Settings → Model Runtime**, select **Bring your
   own model configured in the Splunk AI Tool Kit**, then select the shared
   connection.
5. Start a chat and confirm that it uses the customer-managed model.

The Splunk host must be able to resolve and reach the OIDC token endpoint.
SAIA v2 must be able to resolve and reach the configured model endpoint.
Inference requests can include prompts, conversation context, and Splunk
search results. Review the provider's processing location, access, and
retention before enabling this connection. This workflow is not available on
cloud or cloud-connected stacks.

## Advanced Topics

### Security Context Constraints

When `openshift.grantPrivilegedSCC` is `"true"`, the installer grants
namespace-wide `anyuid` and `privileged` access to the AI workload namespace
and `privileged` access to the Splunk AI Operator namespace.

The Splunk AI Operator sets `seccompProfile: RuntimeDefault` on every workload
pod that it creates: the Ray head and workers, SAIA (v1, v2, v2 worker, NGINX
and the vector DB setup job), SLIM and Weaviate. This seccomp profile prevents a
process from turning off address space layout randomization (PSB SEC-RUN-ASLR). The built-in `anyuid`
SCC does not allow a seccomp profile. Thus the installer also creates the
`splunk-ai-anyuid-seccomp-<namespace>` SCC for the AI workload namespace and
grants it to that namespace. This SCC is a copy of `anyuid` that also allows
`runtime/default`. It has the same priority as `anyuid`, so pods without a
seccomp profile continue to use `anyuid`. If this SCC already exists, the
installer uses it only when it has the same security settings, and stops with
an error when its settings are different. The `clean-all` command deletes the
SCC only when the installer created it.

Set `openshift.grantPrivilegedSCC: false` only when a cluster administrator has
already granted the required SCC access. This setting disables the installer's
namespace-wide SCC grants; it does not remove the workloads' SCC requirements.
In this case, the service accounts in the AI workload namespace must have an
SCC that allows `runAsUser: RunAsAny` and the `runtime/default` seccomp
profile. If they do not, OpenShift admits the AI workload pods with
`restricted-v2` and a random UID, which the workload images do not support.

This setting is not a global SCC switch. The installer applies the following
component-specific grants when deploying the corresponding components:

| Component | Grant |
|---|---|
| cert-manager service accounts | `anyuid` |
| Local Path Provisioner and helper | `privileged` SCC ClusterRoleBindings |
| OpenTelemetry Operator | `privileged` SCC ClusterRoleBinding |
| Splunk Operator namespace, when bundled Splunk is enabled | `privileged` |

The installer records the grants it owns and removes them during `clean-all`.
When cleanup preserves unowned Splunk resources, it also preserves the AI
namespace and Splunk Operator SCC grants needed by those resources.

Use the same namespace and resource names for install and cleanup. SCC cleanup
uses ownership recorded by the installer in `openshift-config` and is
independent of the current `openshift.grantPrivilegedSCC` value. The `clean-all`
command removes only grants recorded as installer-owned.

### Operators and GPU drivers

Node Feature Discovery and the NVIDIA GPU Operator are installed through
Operator Lifecycle Manager. The GPU Operator uses the OpenShift Driver Toolkit;
the installer does not SSH to nodes or install host drivers manually.

| Operator | Subscription | Channel | Namespace | Custom resource |
|---|---|---|---|---|
| Node Feature Discovery | `nfd` | `stable` | `openshift-nfd` | `NodeFeatureDiscovery/nfd-instance` |
| NVIDIA GPU Operator | `gpu-operator-certified` | `v26.3` | `nvidia-gpu-operator` | `ClusterPolicy/gpu-cluster-policy` |

The CatalogSources come from `operators.nfd.catalogSource` and
`operators.gpu.catalogSource`. Operator Lifecycle Manager resolves the
compatible patch release within each configured channel. The generated GPU
ClusterPolicy enables `driver.use_ocp_driver_toolkit`, so OpenShift manages the
node-driver deployment through the Driver Toolkit.

For a disconnected cluster, the relevant catalogs, operand images, GPU driver
images, and Driver Toolkit image must be available through the configured
mirror. The air-gapped workflow handles this content.

### Node labeling and scheduling

The installer applies these labels:

| Nodes | Labels |
|---|---|
| Control-plane nodes | `splunk.ai/node-role=controller`, `splunk.ai/workload-type=control-plane` |
| AI-tier worker nodes | `splunk.ai/node-role=worker`, `splunk.ai/ai-tier-node=true` |

With `openshift.nodeLabelStrategy: auto`, every worker joins the shared AI-tier
pool. With `manual`, only nodes listed under `openshift.nodes` join it. CPU and
GPU schedulers select the same pool; GPU pods additionally request
`nvidia.com/gpu`, which limits them to nodes where the GPU resource is
allocatable. The installer removes a lingering
`nvidia.com/gpu=true:NoSchedule` taint from selected AI-tier nodes so CPU
workloads can also use them.

### Storage and SELinux

The installer can deploy the Local Path Provisioner when `storageClass` is
`local-path`. It labels the host directory for container use through
`oc debug node`, which is why cluster-admin access is required.

Local persistent volumes have node affinity. Changing `openshift.nodes` after
volumes are created can leave replacement pods pending if the original node is
no longer eligible.

### Routes

SAIA and SLIM have separate Routes backed by `ClusterIP` Services. The Routes
use a 600-second timeout and disabled response buffering for long-running and
streaming responses. A Route may return HTTP 503 until its backing Service has
ready endpoints. The generated Routes target HTTP port 8080 and do not include
a Route `spec.tls` configuration.

| Route | Default host | Backing Service |
|---|---|---|
| `saia` | `saia.<ingress-domain>` | `<aiPlatform.name>-saia-saia-service:8080` |
| `slim` | `slim.<ingress-domain>` | `<aiPlatform.name>-slim-slim-service:8080` |

Set `openshift.routes.<feature>.enabled: false` to remove the installer-managed
Route and keep the feature Service available. Removing the feature from
`aiPlatform.features` also removes its installer-managed Route on the next run.
When omitted, the Route switch defaults to `true` for a feature explicitly
listed in `aiPlatform.features`. An empty or omitted feature list keeps the
default SAIA workload internal. An invalid switch value stops the install
before it makes cluster changes.

The installer recognizes the `app.kubernetes.io/managed-by: splunk-ai-installer`
label and unmodified legacy Routes that match the installer's saved apply
configuration. It preserves customer-managed Routes and Routes whose ownership
it cannot confirm on both enabled and disabled runs. The install summary reports
any retained Route and its hostname. Manage exposure on retained Routes using
their existing configuration.

In a pre-existing namespace, `clean-all` uses the same Route ownership check.
When the installer created the namespace, `clean-all` removes the namespace
and its contents.

For the on-prem customer-managed FIPS gateway requirements and the distinction
between gateway TLS and the HTTP Route backends, see the
[customer-managed FIPS ingress reference](../splunk-ai-operator-docs/customer-managed-fips-ingress-requirements.md).
For certificate ownership, validation, and rotation expectations, see the
[customer-managed ingress certificate requirements](../splunk-ai-operator-docs/customer-managed-ingress-certificate-requirements.md).

## Default services and ports

What a default installation turns on and who can reach it. "Any pod" means no
NetworkPolicy restricts the port. The operator's NetworkPolicies limit who can
reach Ray and Weaviate.

| Component | Ports (TCP) | Who can reach it |
|---|---|---|
| SAIA and SLIM (access for Splunk AI Assistant and Splunk AI Toolkit) | Routes: router 80, HTTP. APIs: SAIA nginx and v1 8080, SAIA v2 8000, SLIM 8080 | Routes: clients that can reach the router. APIs: any pod |
| Ray Serve (model inference) | 8000 | Pods in the AI POD namespace, the KubeRay operator, and with `spec.ingress` the Ingress controller |
| Ray dashboard and Jobs API | 8265 | The KubeRay operator and Ray pods in the AI POD namespace. Use `oc port-forward` to open the dashboard. |
| Ray internals | Client server 10001, GCS 6379, dashboard agent 52365, and dynamic ports of the raylet, workers, Serve replicas and vLLM engines | Ray pods only |
| Weaviate (vector database for SAIA) | HTTP 8080, gRPC 50051. Cluster ports 7946 (also UDP), 7947, 8300, 8301 | 8080 and 50051: SAIA pods only (label `ai.splunk.com/vector-db-client: "true"`). Cluster ports: no pod |
| Metrics | SAIA and SLIM 8088; Ray 8080, 44217, 44227; OpenTelemetry sidecar 8888 (only with `otel` on and a Splunk endpoint set) | Any pod. 8888: Ray pods only |
| Bundled Splunk | 8000, 8088, 8089, 9997 | Any pod |
| Splunk AI Operator | Webhook 9443 (HTTPS), metrics 8443 (HTTPS), health 8081 | Any pod. Metrics need RBAC access |
| Other operators | KubeRay 8080, 8082; Splunk Operator 8080, 8081; NVIDIA GPU Operator 8080, DCGM 5555, exporters 9400 and 8000; cert-manager 9402 and its webhook; OpenTelemetry Operator 8443, 9443, 8081; NFD 8443 | Any pod |

- **Off by default:** the Weaviate profiler (6060) and the usage reports of Ray,
  vLLM and Weaviate to their vendors.
- **Outbound:** SAIA and SLIM to the Splunk management port 8089; the operator,
  the Ray pods and SAIA to the object store; the OpenTelemetry sidecar to the
  bundled Splunk HEC port 8088, when it is on.
- **To turn something off:** remove `saia` or `slim` from `aiPlatform.features`
  (an empty list deploys SAIA for internal access); set `openshift.routes.<feature>.enabled: false`
  to delete only the Route; or set `spec.sidecars.otel: false` on the AIPlatform
  to remove 8888. The other ports have no installer setting.
- **Cannot be turned off:** the Ray internals and vLLM engine ports (Ray needs
  them), the Ray client server 10001 (not used by the AI POD) and the Weaviate
  cluster ports (not used by one replica). The NetworkPolicies limit who can
  reach them.
- **Inspect the configuration:** the operator logs an `operator listeners` line
  at startup and an `AI Pod feature configuration` line for each AIPlatform and
  spec generation. The feature line reports configured settings and operator
  defaults. The installer lists both Route outcomes after every successful
  `install`.

```bash
oc logs -n splunk-ai-operator-system deploy/splunk-ai-operator-controller-manager | grep -E 'operator listeners|AI Pod feature configuration'
```

## Security and production considerations

- The supported production deployment exposes SAIA and SLIM through HTTP
  Routes. HTTPS Route TLS and workload mTLS are not configured, supported, or
  qualified by this installation workflow.
- `images.registryInsecure` is unrelated to SAIA and SLIM transport. It
  defaults to `true` for a plain-HTTP registry; set it to `false` for a trusted
  HTTPS registry so registry TLS verification remains enabled.
- Keep registry and object-store credentials out of source control. Manage
  OpenShift secret encryption, RBAC, audit logging, and credential rotation
  according to the customer's cluster-security policy.
- The installer requires cluster-admin privileges and records whether it
  created shared resources and namespaces. Use a dedicated AI POD namespace:
  `clean-all` deletes that namespace in full when the installer created it.
- Do not apply a generic deny-all NetworkPolicy without a tested allowlist. A
  policy must preserve OpenShift router ingress, DNS, Operator and webhook
  traffic, same-namespace service calls, object-store access, and the required
  Splunk management and HEC flows.
- Back up the object-store runtime data and required persistent volumes. The
  installer does not provide a backup or disaster-recovery workflow.
- External Splunk integration is limited to JWT validation through its
  management issuer on port 8089. The current installer configures HEC and
  OpenTelemetry only for the bundled Splunk deployment.

### Data handling and retention

The data AI POD processes depends on the installed Splunk apps and enabled features.

| Data | Why it is used | Where it is processed or stored |
| --- | --- | --- |
| Chat prompts, replies, titles, and tool results | Generate answers, display chat history, and resume a conversation | SAIA and the selected model. SAIA v2 can store chats in the customer object store. |
| Chat and response IDs, ownership metadata, and checkpoints | Associate data with the right chat and resume agent work | SAIA, conversation storage, and configured checkpoint storage. |
| SPL history, user and role attributes, saved reports, and macro, lookup, or field summaries | Retrieve past searches and ground responses in Splunk data | SAIA and Weaviate when enabled. Supported field summaries can use the object store. |
| Toolkit inputs, forecasts, model weights, and staging metadata | Run the selected model and return predictions | SLIM, model workloads, the Splunk app, and the configured model store. |
| Queued uploads, retry state, and failed-task payloads | Process uploads and investigate or retry failures | SAIA workers and the customer object store. |
| Tokens, signing-key references, and storage or HEC credentials | Validate identities and authorize access to configured services | The components that use the relevant service. |
| Request status, timing, and source address, plus health metrics and audit or usage events | Diagnose failures, monitor workloads, and record access or usage | Cluster logs and events, customer Splunk HEC and indexes, as configured. |

- **Retention.** Context Off does not erase previous uploads. Chat deletion can
  leave separate Splunk audit and usage copies. Verify the effective retention
  for objects and versions, vectors, failed tasks, indexes, and backups.
- **Telemetry and egress.** The Operator sets vendor telemetry opt-outs for Ray,
  vLLM, and Weaviate. Check effective settings after upgrades or overrides.
  Customer HEC metrics and Splunk Products Telemetry have separate controls.
  For external model traffic, see [Bring Your Own LLM](#bring-your-own-llm).
- **Support.** The installer's `diagnose` command creates a local archive with
  installer logs, resource details, events, and current and previous pod logs
  across accessible namespaces. The config copy redacts selected credentials.
  Review logs and resource details for customer data before sharing.

## Troubleshooting

Use [`openshift-troubleshooting.md`](./openshift-troubleshooting.md) for the
complete OpenShift installer, Operator Lifecycle Manager, GPU, storage,
air-gap, workload, Route, and Splunk app troubleshooting workflow.

## Uninstall

```bash
CONFIG_FILE="$CONFIG_FILE" ./openshift_with_stack.sh clean-all
```

This leaves the OpenShift cluster and its nodes running. If the installer
created the AI POD namespace, cleanup normally deletes that namespace and
everything later added to it. If the namespace existed before installation,
cleanup preserves it while removing the configured AIPlatform, SAIA and SLIM
Routes, and installer-created configuration. Always use a dedicated AI POD
namespace.

Cleanup removes the configured Splunk Standalone only when the installer
recorded it as installer-owned, whatever the current `splunk.enabled` value.
Unowned Standalone, Splunk defaults, or derived HEC resources with the
configured names are preserved. Their presence also preserves the AI POD
namespace, Splunk Operator and its namespace/CRDs, required SCC grants, and
shared configuration (`splunk-defaults`, the derived HEC secret, and
`minio-credentials`), and cleanup keeps their ownership records. This avoids
indirectly deleting or breaking the retained Splunk installation. Other
installer-owned components are cleaned up normally. Installer versions before
this change did not record bundled Splunk; to remove that Splunk, delete the
Standalone, `splunk-defaults`, and the derived HEC secret, then run `clean-all`
again.
