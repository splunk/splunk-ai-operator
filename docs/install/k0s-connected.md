---
title: Bare metal or VMs (internet connected)
parent: Install
nav_order: 1
description: "Install AI Tier on your own Linux servers or VMs when the nodes can reach the internet."
---

# Install on bare metal or VMs (internet connected)

**You are here:** steps 3 to 5 of [Install in 7 steps](../get-started/install-in-7-steps.md). Before you start, finish steps 1 and 2: [choose your path](../get-started/choose-your-path.md) and [plan your deployment](../get-started/plan.md).

The installer builds a [k0s](../reference/glossary.md#k0s) Kubernetes cluster on your servers and deploys AI Tier on it. Use this guide when the installer host and cluster nodes can reach the internet. If they can't, use [the air-gapped guide](k0s-air-gapped.md).

## Before you begin

You need:

- The machines in [Hardware and GPU support](../reference/hardware-gpus.md#bare-metal-or-vms-k0s).
- A [supported operating system](../reference/compatibility.md#operating-systems-bare-metal-or-vms) on every node, the same family and version across the cluster.
- An install user with passwordless sudo on every node, and an SSH key the installer host can use to reach them.
- An S3-compatible bucket with its endpoint and credentials.
- The [network ports](../reference/network-ports.md) open.
- A separate installer host. See [Installer host](../get-started/plan.md#installer-host).

<!-- BEGIN GENERATED: smallest-k0s -->

The smallest supported bare metal or VMs deployment uses a separate installer host plus 1 controller, 1 CPU worker, and GPU workers: 2 for the L40S or H100 option, or 1 with 2 GPUs for the RTX PRO 6000 option.

<!-- END GENERATED: smallest-k0s -->

## Prepare the installer host

Install the tools the installer uses. On the installer host:

<details markdown="block">
<summary>Show the tool installation commands</summary>

<!-- BEGIN GENERATED: installer-tools -->

```bash
sudo dnf install -y ca-certificates curl git jq openssh-clients tar wget

# kubectl, matching the k0s version the installer uses
curl -fsSLO "https://dl.k8s.io/release/v1.36.1/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl && rm -f kubectl

# Helm 3
curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash

# yq
sudo curl -fsSL https://github.com/mikefarah/yq/releases/download/v4.44.1/yq_linux_amd64 -o /usr/local/bin/yq
sudo chmod +x /usr/local/bin/yq

# crane (copies container images without a Docker daemon)
curl -fsSL https://github.com/google/go-containerregistry/releases/download/v0.21.9/go-containerregistry_Linux_x86_64.tar.gz -o /tmp/crane.tar.gz
tar -xzf /tmp/crane.tar.gz -C /tmp crane
sudo install -o root -g root -m 0755 /tmp/crane /usr/local/bin/crane && rm -f /tmp/crane.tar.gz /tmp/crane
```

Check the tools:

```bash
kubectl version --client && helm version && git --version && jq --version && yq --version && crane version
```

<!-- END GENERATED: installer-tools -->

</details>

## Step 3: Get the installer

Clone the repository at the ref for this release:

<!-- BEGIN GENERATED: clone -->

```bash
git clone -b release/v1.0.1 --single-branch https://github.com/splunk/splunk-ai-operator.git
cd splunk-ai-operator/tools/ai-tier-cluster-setup
```

Use this ref for AI Tier 1.0.1. Every command on this site assumes it.

<!-- END GENERATED: clone -->

If you can't use `git`, download the same ref as a ZIP from GitHub and extract it.

## Step 4: Configure

1. Copy the template and protect your SSH key:

   ```bash
   cp k0s-cluster-config.yaml my-cluster-config.yaml
   chmod 600 /path/to/your/ssh-private-key
   ```

2. Edit `my-cluster-config.yaml` and replace every value marked `CHANGE THIS`. The settings that matter most:

   | Setting | What to set |
   |---|---|
   | `cluster.name`, `cluster.sshUser`, `cluster.sshKeyPath` | Cluster name, and the SSH user and private key the installer uses to reach the nodes |
   | `nodes.cpuWorkers`, `nodes.gpuWorkers` | How many CPU and GPU workers you have |
   | `nodes.existingIPs.controllers` | The controller's address |
   | `nodes.existingIPs.workers` | Worker addresses. **List the CPU workers first, then the GPU workers**, in the same numbers as above. |
   | `storage.objectStore` | `type` (`aws`, `s3compat`, `minio`, or `seaweedfs`), `bucket`, `endpoint`, and credentials |
   | `aiPlatform.defaultAcceleratorType` | `L40S`, `H100`, or `RTX_PRO_6000_BLACKWELL`, matching your GPU workers |
   | `splunk.enabled` | `false` to connect your existing Splunk Enterprise. `true` also deploys an in-cluster Splunk for testing. |
   | `splunk.trustedIssuers` | Your search head's issuer, for example `https://splunk.example.com:8089`. See [Set up trust with your search head](../connect/splunk-enterprise.md). Setting it now saves a second install run later. |

   Every section is described in the [Configuration reference](../reference/configuration.md).

## Step 5: Validate and install

Run all commands from `tools/ai-tier-cluster-setup`.

1. Validate the configuration. Fix everything it reports before you continue.

   ```bash
   CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh validate
   ```

2. Start a `tmux` or `screen` session, so a dropped SSH connection doesn't stop the install. Then run:

   ```bash
   CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh install
   ```

   The installer asks whether to download the model weights from Hugging Face and stage them in your bucket. Answer **yes** on a first install, or **no** if the models are already staged. It then shows the install plan and asks you to type `yes` to start. To run without prompts, add `--silent`; it then uses `storage.modelStaging.enabled` from your configuration.

3. In another terminal, follow the log:

   ```bash
   tail -f logs/k0s-install-*.log
   ```

4. When the installer finishes, [check the platform](verify.md). The installer can report success a few minutes before all model services are ready.

How long it takes:

<!-- BEGIN GENERATED: install-time -->

- **First install:** 3 to 7 hours, mostly model download.
- **Repeat install:** 30 to 60 minutes when models are already staged.

<!-- END GENERATED: install-time -->

If the install stops partway, fix the cause shown in the log and run the same `install` command again. If only the worker joins failed, `join-workers` resumes them. See [Installation problems](../troubleshoot/install-issues.md).

## Next step

Step 6: [Connect Splunk](../connect/index.md).

## More detail

Every installer option, including node labels, image pull secrets, and environment variables, is in the [complete k0s guide](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/k0s-readme.md). You don't need it for a standard install. To list the installer's commands, run `./k0s_cluster_with_stack.sh` with no arguments.
