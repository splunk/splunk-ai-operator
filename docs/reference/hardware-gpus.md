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
| NVIDIA RTX PRO 6000 Blackwell (96 GB) | Supported: 2 in total, for example 1 GPU worker with 2 GPUs | Supported: 2 per AI tier worker | `RTX_PRO_6000_BLACKWELL` |
| Other NVIDIA GPUs (for example H200, B200, A10, V100) | Not supported | Not supported | n/a |
<!-- END GENERATED: gpus -->

## Bare metal or VMs (k0s)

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

Cloud equivalents used in testing: `g6e.12xlarge` for the L40S option and `p5.4xlarge` for the H100 option.

## Cisco AI POD for Splunk

<!-- BEGIN GENERATED: hw-ai-pod -->
| Node | Count | CPU | Memory | Disk | Notes |
|---|---|---|---|---|---|
| AI tier worker, scale factor 1 (minimum) | 1 | 64 allocatable vCPU | 256 GiB | 1 TiB | 2 × NVIDIA RTX PRO 6000 Blackwell (96 GB) |
| AI tier worker, scale factor 2 | 1 | 128 allocatable vCPU | 512 GiB | 2 TiB | 4 × NVIDIA RTX PRO 6000 Blackwell (96 GB) |

The reference AI POD configuration is a Cisco UCS C845A M8 with 2 × RTX PRO 6000 Blackwell GPUs.
<!-- END GENERATED: hw-ai-pod -->

## Storage

Each GPU worker needs fast local disk for model files. Object storage is separate:

<!-- BEGIN GENERATED: storage -->
- **Type:** S3-compatible: Amazon S3, MinIO, or SeaweedFS
- **Capacity:** 500 GB or more. The model weights are more than 120 GB; plan about 250 GB for them with headroom, plus about 100 GB for runtime data.
<!-- END GENERATED: storage -->

## Sizing

The minimums above run every 1.0.0 capability with one copy of each model. To serve more requests at once, add GPUs and raise the scale factor. See [Scale AI tier](../operate/scale.md).
