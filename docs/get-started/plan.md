---
title: Plan your deployment
parent: Get started
nav_order: 3
description: "Everything to have ready before you install: people, Splunk, hardware, network, storage."
---

# Plan your deployment

Use this page as a checklist. Each section says who usually owns the item, so you can send it to the right team before install day.

## Checklist

- [ ] [Your team has the skills](#people-and-skills) to run a Kubernetes cluster with GPUs.
- [ ] [Splunk Enterprise and app versions](#splunk-enterprise-and-apps) are supported.
- [ ] [The platform and operating systems](#platform-and-operating-systems) are supported.
- [ ] [Hardware](#hardware) is sized and the GPUs are supported.
- [ ] [Object storage](#object-storage) is available.
- [ ] [Network ports](#network) are open between all the machines that need to talk.
- [ ] [A load balancer and TLS certificate](#https-address-for-ai-tier) for AI tier are ready.
- [ ] [An installer host](#installer-host) is ready.
- [ ] For air-gapped sites, [a private registry](#air-gapped-sites) is ready.
- [ ] Your security team has reviewed [what leaves your environment](overview.md#what-leaves-your-environment).
- [ ] You have [time for the first install](#how-long-it-takes).

## People and skills

**Owner: platform or infrastructure team.**

AI tier runs on Kubernetes with NVIDIA GPUs. The installer automates setup, but someone on your team needs to be comfortable with:

- Linux administration: packages, sudo, SSH keys, and disks.
- Kubernetes basics: reading pod status and logs with `kubectl` (or `oc` on OpenShift).
- NVIDIA GPU drivers on your chosen operating system.
- Your network, firewall, load balancer, and TLS certificates.
- Splunk Enterprise administration: installing apps and changing authentication settings on the search head.

## Splunk Enterprise and apps

**Owner: Splunk admin.**

<!-- BEGIN GENERATED: compat-splunk -->
| Component | Bare metal or VMs (k0s) | Cisco AI POD (OpenShift) | Notes |
|---|---|---|---|
| Splunk Enterprise | 10.2 | 10.2 | Splunk Enterprise 10.4 isn't supported in 1.0.0. See [Known issues](../troubleshoot/known-issues.md). |
| [Splunk AI Assistant](https://splunkbase.splunk.com/app/7245) | 2.3.6 | 2.3.6 |  |
| [Splunk AI Toolkit](https://splunkbase.splunk.com/app/2890) | 6.1.0 or later | 6.1.0 |  |
<!-- END GENERATED: compat-splunk -->

You need admin access to the search head where analysts use Splunk AI Assistant and the AI Toolkit.

## Platform and operating systems

**Owner: platform team.**

<!-- BEGIN GENERATED: compat-platforms -->
| Deployment path | Kubernetes | Installer host OS | Node OS | Status |
|---|---|---|---|---|
| Bare metal or VMs (k0s, installed by AI tier) | k0s v1.36.1 (validated) | RHEL 9.8 or RHEL 10.2 (x86_64) | RHEL 9.8, RHEL 10.2, or Ubuntu 24.04 | Supported |
| Cisco AI POD for Splunk (OpenShift) | OpenShift Container Platform 4.21.x | RHEL 9.8 or RHEL 10.2; macOS 26.5.2 for connected installs only | RHCOS 9.6 | Supported |
| Amazon EKS and other existing Kubernetes | Not qualified | n/a | n/a | Not qualified in 1.0.0 |
<!-- END GENERATED: compat-platforms -->

For bare metal or VMs, the installer host and cluster nodes must match one of these combinations:

<!-- BEGIN GENERATED: os-matrix -->
| Mode | Installer host | Cluster nodes | Also needed |
|---|---|---|---|
| Connected | RHEL 9.8 or RHEL 10.2 | RHEL 9.8, RHEL 10.2, or Ubuntu 24.04 | SSH from the installer to every node; outbound internet on installer and nodes |
| Air-gapped, RHEL 9.8 nodes | RHEL 9.8 | RHEL 9.8 | Installer has internet and SSH to nodes; `createrepo_c` on the installer |
| Air-gapped, RHEL 10.2 nodes | RHEL 10.2 | RHEL 10.2 | As above, plus the `kernel-modules-extra` closure |
| Air-gapped, Ubuntu 24.04 nodes | RHEL 9.8 | Ubuntu 24.04 | As above, plus Podman or Docker on the installer for the `.deb` closure |
<!-- END GENERATED: os-matrix -->

All cluster nodes need passwordless sudo for the install user and Python 3.8 or later.

## Hardware

**Owner: infrastructure team.**

### Bare metal or VMs (k0s)

<!-- BEGIN GENERATED: hw-k0s -->
| Node | Count | CPU | Memory | Disk | Notes |
|---|---|---|---|---|---|
| Controller | 1 (not highly available) | 4 cores | 8 GB | 100 GB | Kubernetes control plane |
| CPU worker | 1 or more | 8 cores | 32 GB | 200 GB | Vector database, Ray head, SAIA API, SLIM, data loader, optional in-cluster Splunk |
| GPU worker, L40S option | 2 minimum | 48 vCPU | 384 GiB | 500 GB | 4 × NVIDIA L40S (48 GB) per node; 8 GPUs total |
| GPU worker, H100 option | 2 minimum | 16 vCPU | 256 GiB | 500 GB | 1 × NVIDIA H100 (80 GB) per node; 2 GPUs total |
| GPU worker, RTX PRO 6000 option | 1 minimum | 64 vCPU | 256 GiB | 500 GB | 2 × NVIDIA RTX PRO 6000 Blackwell (96 GB); 2 GPUs total |

The smallest supported bare metal or VMs deployment uses a separate installer host plus 1 controller, 1 CPU worker, and GPU workers: 2 for the L40S or H100 option, or 1 with 2 GPUs for the RTX PRO 6000 option. Choose **one** GPU option for the whole cluster; don't mix GPU types. A single model can't use GPUs on more than one node.
<!-- END GENERATED: hw-k0s -->

### Cisco AI POD for Splunk

<!-- BEGIN GENERATED: hw-ai-pod -->
| Node | Count | CPU | Memory | Disk | Notes |
|---|---|---|---|---|---|
| AI tier worker, scale factor 1 (minimum) | 1 | 64 allocatable vCPU | 256 GiB | 1 TiB | 2 × NVIDIA RTX PRO 6000 Blackwell (96 GB) |
| AI tier worker, scale factor 2 | 1 | 128 allocatable vCPU | 512 GiB | 2 TiB | 4 × NVIDIA RTX PRO 6000 Blackwell (96 GB) |

The reference AI POD configuration is a Cisco UCS C845A M8 with 2 × RTX PRO 6000 Blackwell GPUs.
<!-- END GENERATED: hw-ai-pod -->

For the full list of GPUs and what each path supports, see [Hardware and GPU support](../reference/hardware-gpus.md).

## Object storage

**Owner: storage team.**

<!-- BEGIN GENERATED: storage -->
- **Type:** S3-compatible: Amazon S3, MinIO, or SeaweedFS
- **Capacity:** 500 GB or more. The model weights are more than 120 GB; plan about 250 GB for them with headroom, plus about 100 GB for runtime data.
<!-- END GENERATED: storage -->

You need the bucket name, endpoint, and credentials during configuration. You're responsible for encryption at rest and FIPS settings on your object store.

## Network

**Owner: network team.**

Three groups of paths need to be open. The full list with port numbers is in [Network ports](../reference/network-ports.md).

- Between the cluster nodes, and from the installer host to the nodes (Kubernetes and SSH).
- From your search head and analysts' browsers to AI tier (HTTPS), and from AI tier back to your search head's management port, so AI tier can verify Splunk's tokens.
- From the nodes and installer host to your container registry and object storage.

### Internet access during install

Connected installs download from these sites. Air-gapped installs need them on the installer host only. Some security teams block Hugging Face, so check this list with them early.

| From | Site | What for |
|---|---|---|
| Installer host | `huggingface.co` | Model weights |
| Installer host | `github.com`, `raw.githubusercontent.com` | cert-manager, NVIDIA device plugin, and Local Path Provisioner manifests |
| Installer host | `prometheus-community.github.io`, `open-telemetry.github.io`, `ray-project.github.io` | Helm charts |
| Installer host, nodes | `docker.io`, `quay.io`, and the registries used by the cert-manager, NVIDIA, and Prometheus charts | Container images, unless you mirror them to your own registry |
| All nodes | `get.k0s.sh` | The k0s binary |
| All nodes | Your OS package repositories | Packages such as `python3-pyyaml` and kernel headers |
| GPU nodes | `developer.download.nvidia.com`, `nvidia.github.io` | NVIDIA driver and container toolkit |
| GPU nodes (RHEL) | `dl.fedoraproject.org` | EPEL, for DKMS |

For connected installs, the installer host and the nodes also need outbound internet access to download container images (Docker Hub), packages, Kubernetes components, and model weights (Hugging Face).

## HTTPS address for AI tier

**Owner: network team.**

Splunk Web uses HTTPS, so the AI tier endpoints need an HTTPS address too. For production on bare metal or VMs, that means a load balancer with a DNS name and a TLS certificate in front of AI tier. On a Cisco AI POD, OpenShift Routes can provide it. See [Find your AI tier endpoints](../connect/endpoints.md#give-ai-tier-an-https-address).

## Installer host

**Owner: platform team.**

The installer runs from a separate Linux machine, not from a cluster node.

- **Bare metal or VMs:** RHEL 9.8 or RHEL 10.2 (x86_64), with SSH access to every node. For model staging, allow 250 GB of free disk, 16 GB of RAM, and 4 cores.
- **Cisco AI POD:** RHEL 9.8, RHEL 10.2, or macOS (connected installs only), with `oc` access to the cluster as cluster-admin.

The install runs for hours. Run it inside `tmux` or `screen` so a dropped SSH session doesn't stop it.

## Air-gapped sites

**Owner: platform and security teams.**

- A private container registry the cluster can pull from.
- An installer host that can reach the internet (to stage images, packages, and models) **and** reach the cluster nodes over SSH.
- For GPU nodes: `createrepo_c` on the installer if any GPU node runs RHEL, or Podman or Docker if any GPU node runs Ubuntu.

Read [Install on bare metal or VMs (air-gapped)](../install/k0s-air-gapped.md) before you plan an air-gapped site.

## How long it takes

<!-- BEGIN GENERATED: install-time -->
- **First install:** 3 to 7 hours, mostly model download.
- **Repeat install:** 30 to 60 minutes when models are already staged.
<!-- END GENERATED: install-time -->

## Next step

[Install in 7 steps](install-in-7-steps.md).
