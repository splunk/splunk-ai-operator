---
title: Scale AI tier
parent: Operate
nav_order: 1
description: "Add worker nodes and raise model capacity."
---

# Scale AI tier

You add capacity in two steps: first add GPUs to the cluster, then raise the scale factor so AI tier uses them.

## 1. Add GPU capacity

**Bare metal or VMs (k0s):** add the new workers to `nodes.existingIPs.workers` in your configuration, keeping CPU workers first, and update `nodes.cpuWorkers` or `nodes.gpuWorkers`. Then run, from `tools/ai-tier-cluster-setup`:

```bash
CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh join-workers
```

All GPU workers in a cluster must use the same GPU type. A single model can't use GPUs on more than one node.

**Cisco AI POD (OpenShift):** add AI tier workers that meet the [hardware requirements](../reference/hardware-gpus.md#cisco-ai-pod-for-splunk). With `openshift.nodeLabelStrategy: manual`, add them to `openshift.nodes`.

## 2. Raise the scale factor

`aiPlatform.scaleFactor` runs the whole platform at a multiple of its normal capacity. It scales model replicas and GPU worker pods together, so you don't need to know which models use which GPUs.

```yaml
aiPlatform:
  scaleFactor: 2
```

Use a whole number of 1 or higher. The default is 1. Scale factor 2 needs twice the GPUs; on a Cisco AI POD, that's an AI tier worker with 4 GPUs, 128 vCPU, 512 GiB of memory, and 2 TiB of disk. Then rerun the `install` command for your path to apply it.

{: .warning }
Lowering the scale factor causes downtime while workloads are resized. Plan it for a maintenance window.
