---
title: Bare metal or VMs (air-gapped)
parent: Install
nav_order: 2
description: "Install AI Tier on Linux servers or VMs whose nodes have no internet access."
---

# Install on bare metal or VMs (air-gapped)

**You are here:** steps 3 to 5 of [Install in 7 steps](../get-started/install-in-7-steps.md). Before you start, finish steps 1 and 2: [choose your path](../get-started/choose-your-path.md) and [plan your deployment](../get-started/plan.md).

Use this guide when the cluster nodes can't reach the internet. An installer host stages everything the cluster needs, pushes container images to your private registry, uploads model weights to your object storage, and installs the cluster over SSH.

## How an air-gapped install works

![The installer host downloads from the internet, pushes images to your private registry, uploads models to your object storage, and installs the cluster nodes over SSH. The nodes have no internet access and pull from your registry and storage.]({{ '/assets/diagrams/air-gapped.svg' | relative_url }})


## Before you begin

{: .warning }
In 1.0.1 the installer host must reach **both** the internet and the cluster nodes over SSH. Sites where no machine may bridge the two networks, such as classified enclaves, can't use this procedure as written. Contact your Splunk account team before you plan such a site.

You need everything in the [internet connected guide's Before you begin](k0s-connected.md#before-you-begin), plus:

- A private container registry the nodes can pull from, with credentials to push to it and, if it requires them, credentials for the nodes to pull.
- An installer host whose operating system matches your nodes:

<!-- BEGIN GENERATED: os-matrix -->

| Mode | Installer host | Cluster nodes | Also needed |
|---|---|---|---|
| Internet connected | RHEL 9.8 or RHEL 10.2 | RHEL 9.8, RHEL 10.2, or Ubuntu 24.04 | SSH from the installer to every node; outbound internet on installer and nodes |
| Air-gapped, RHEL 9.8 nodes | RHEL 9.8 | RHEL 9.8 | Installer has internet and SSH to nodes; `createrepo_c` on the installer |
| Air-gapped, RHEL 10.2 nodes | RHEL 10.2 | RHEL 10.2 | As above, plus the `kernel-modules-extra` closure |
| Air-gapped, Ubuntu 24.04 nodes | RHEL 9.8 | Ubuntu 24.04 | As above, plus Podman or Docker on the installer for the `.deb` closure |

<!-- END GENERATED: os-matrix -->

- At least 250 GB of free disk on the installer host for staging.

## Prepare the installer host

1. Install the tools from the [internet connected guide](k0s-connected.md#prepare-the-installer-host).
2. Install the extra tool for your node operating system. The installer uses it to build offline packages, including GPU drivers.

   ```bash
   sudo dnf install -y createrepo_c   # if your nodes run RHEL
   sudo dnf install -y podman         # if your nodes run Ubuntu 24.04
   df -h /                            # confirm free space for staging
   ```

## Step 3: Get the installer and stage content

### Get the installer

<!-- BEGIN GENERATED: clone -->

```bash
git clone -b release/v1.0.1 --single-branch https://github.com/splunk/splunk-ai-operator.git
cd splunk-ai-operator/tools/ai-tier-cluster-setup
```

Use this ref for AI Tier 1.0.1. Every command on this site assumes it.

<!-- END GENERATED: clone -->

### Mirror container images

Copy the AI Tier images into your private registry. Log in to your registry first. This is the 1.0.1 image list:

<!-- BEGIN GENERATED: mirror-images -->

```bash
REGISTRY="registry.example.com"   # your private registry
for image in \
  docker.io/splunk/ai-tier-saia-data-loader:v1.0.1 \
  docker.io/splunk/ai-tier-saia-api-v2:v1.0.1 \
  docker.io/splunk/ai-tier-saia-api:v1.0.1 \
  docker.io/splunk/ai-tier-ray-head:v1.0.1 \
  docker.io/splunk/ai-tier-ray-worker:v1.0.1 \
  docker.io/splunk/splunk-ai-operator:v1.0.1 \
  docker.io/splunk/ai-tier-slim-service:v1.0.1 \
  docker.io/splunk/splunk:10.2-rhel9 \
  docker.io/splunk/splunk-operator:3.0.0 \
  docker.io/semitechnologies/weaviate:stable-v1.28-007846a \
  docker.io/otel/opentelemetry-collector-contrib:0.122.1 \
  docker.io/fluent/fluent-bit:1.9.6 \
  docker.io/library/nginx:1.27-alpine; do
  crane copy "${image}" "${REGISTRY}/${image#docker.io/}"
done
```

<!-- END GENERATED: mirror-images -->

### Stage model weights

The model weights (10 models, more than 120 GB) come from Hugging Face and must be in your bucket before AI Tier can answer requests. The installer host downloads them and uploads them to your bucket. Choose one:

- **During install:** when `install` asks whether to download and stage the models, answer **yes**.
- **Before install:** run the staging step on its own, for example while you finish the configuration:

  ```bash
  CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh stage-artifacts
  ```

If the models are already in the bucket, answer **no** when `install` asks.

### GPU drivers for offline nodes

You don't run anything extra here. During `install`, the installer builds the NVIDIA driver and container toolkit packages for your GPU nodes on the installer host, using the tool you installed above, and installs them on the nodes over SSH.

{: .important }
The driver package matches the kernel version on the GPU nodes at install time. If you update a GPU node's kernel later, rebuild the driver package. See [GPU nodes in air-gapped environments](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/deployment-guide.md#gpu-nodes-in-air-gapped-environments).

## Step 4: Configure

1. Copy the air-gapped template and protect your SSH key:

   ```bash
   cp k0s-airgapped-config.yaml my-cluster-config.yaml
   chmod 600 /path/to/your/ssh-private-key
   ```

2. Set everything in the [internet connected guide's step 4 table](k0s-connected.md#step-4-configure). Keep `cluster.airgap: true`, which the template already sets.

3. Point the cluster at your registry:

   ```yaml
   images:
     registry: registry.example.com   # the registry you mirrored the images to
     registryInsecure: false          # the template default is true, which is only for a plain-HTTP registry
   ```

4. If your registry needs credentials to pull, add them under `imagePullSecrets`. See the [Configuration reference](../reference/configuration.md).

## Step 5: Validate and install

Run all commands from `tools/ai-tier-cluster-setup`.

1. Validate the configuration. Fix everything it reports before you continue.

   ```bash
   CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh validate
   ```

2. Start a `tmux` or `screen` session. Then run:

   ```bash
   CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh install
   ```

   The installer stages the offline k0s and GPU driver packages on the installer host, then installs them on the nodes. Answer the model staging question as described in [Stage model weights](#stage-model-weights), then type `yes` to start.

3. In another terminal, follow the log:

   ```bash
   tail -f logs/k0s-install-*.log
   ```

4. When the installer finishes, [check the platform](verify.md). The installer can report success a few minutes before all model services are ready.

If the install stops partway, fix the cause shown in the log and run the same `install` command again.

## Next step

Step 6: [Connect Splunk](../connect/index.md). To install the Splunk apps on an air-gapped search head, download them from Splunkbase on a machine with internet access and copy the files over.

## More detail

[Air-gapped deployment](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/k0s-readme.md#air-gapped-deployment) in the complete k0s guide covers every air-gap option and environment variable. You don't need it for a standard install.
