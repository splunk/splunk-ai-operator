---
title: Hardware and GPU support
parent: Reference
nav_order: 2
description: "Minimum node sizes and supported GPUs for each deployment path."
---

# Hardware and GPU support

## GPUs

<!-- BEGIN GENERATED: gpus -->

| GPU | Bare metal or VMs (k0s) | Cisco AI POD (OpenShift) | `aiPlatform.defaultAcceleratorType` |
|---|---|---|---|
| NVIDIA L40S (48 GB) | Supported: 4 per node, 2 nodes | Not qualified | `L40S` |
| NVIDIA H100 (80 GB) | Supported: 1 per node, 2 nodes | Not qualified | `H100` |
| NVIDIA RTX PRO 6000 Blackwell (96 GB) | Supported: 2 in total, for example 1 GPU worker with 2 GPUs | Supported: 2 per AI Tier worker | `RTX_PRO_6000_BLACKWELL` |
| Other NVIDIA GPUs (for example H200, B200, A10, V100) | Not supported | Not supported | n/a |

<!-- END GENERATED: gpus -->

## Bare metal or VMs (k0s)

<!-- BEGIN GENERATED: hw-k0s -->

**Every cluster** has these nodes:

| Node | Count | CPU | Memory (RAM) | Disk | Node details |
|---|---|---|---|---|---|
| Controller | 1 (not highly available) | 4 cores | 8 GB | 100 GB | Kubernetes control plane |
| CPU worker | 1 or more | 8 cores | 32 GB | 200 GB | AI Tier services, and the optional in-cluster Splunk for testing |

**Plus GPU workers for one GPU option.** Choose **one** row. Don't mix GPU types in a cluster. CPU, memory, and disk are per GPU worker.

| GPU option | GPU workers | GPUs per worker | GPU memory (VRAM) per GPU | Total GPUs | CPU | Memory (RAM) | Disk |
|---|---|---|---|---|---|---|---|
| NVIDIA L40S | 2 | 4 | 48 GB | 8 | 48 vCPU | 384 GiB | 500 GB |
| NVIDIA H100 | 2 | 1 | 80 GB | 2 | 16 vCPU | 256 GiB | 500 GB |
| NVIDIA RTX PRO 6000 Blackwell | 1 | 2 | 96 GB | 2 | 64 vCPU | 256 GiB | 500 GB |

The smallest supported bare metal or VMs deployment uses a separate installer host plus 1 controller, 1 CPU worker, and GPU workers: 2 for the L40S or H100 option, or 1 with 2 GPUs for the RTX PRO 6000 option. A single model can't use GPUs on more than one node.

<!-- END GENERATED: hw-k0s -->

Cloud equivalents used in testing: `g6e.12xlarge` for the L40S option and `p5.4xlarge` for the H100 option.

## Cisco AI POD for Splunk

<!-- BEGIN GENERATED: hw-ai-pod -->

| Node | Count | CPU | Memory (RAM) | Disk | Node details |
|---|---|---|---|---|---|
| AI Tier worker | 1 | 64 allocatable vCPU | 256 GiB | 1 TiB | 2 × NVIDIA RTX PRO 6000 Blackwell, 96 GB of GPU memory (VRAM) each |

The reference AI POD configuration is a Cisco UCS C845A M8 with 2 × RTX PRO 6000 Blackwell GPUs. This is the minimum. To serve more requests, add GPUs and raise the scale factor. See [Scale AI Tier](../operate/scale.md).

<!-- END GENERATED: hw-ai-pod -->

## Storage

Each GPU worker needs fast local disk for model files. Object storage is separate:

<!-- BEGIN GENERATED: storage -->

- **Type:** S3-compatible: Amazon S3, MinIO, or SeaweedFS
- **Capacity:** 500 GB or more. The model weights are more than 120 GB; plan about 250 GB for them with headroom, plus about 100 GB for runtime data.

<!-- END GENERATED: storage -->

## Sizing

The minimums above run every 1.0.1 capability with one copy of each model. To serve more requests at once, add GPUs and raise the scale factor. See [Scale AI Tier](../operate/scale.md).
