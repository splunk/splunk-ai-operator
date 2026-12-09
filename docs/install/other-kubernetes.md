---
title: Other Kubernetes platforms
parent: Install
nav_order: 4
description: "Amazon EKS, Helm, and other existing Kubernetes clusters: what's available and what's qualified."
---

# Other Kubernetes platforms

AI tier 1.0.0 is qualified on two paths only: [bare metal or VMs with k0s](k0s-connected.md) and [Cisco AI POD for Splunk](ai-pod-openshift.md). Installing on another Kubernetes cluster, such as Amazon EKS, Rancher RKE2, or an OpenShift cluster that isn't an AI POD, isn't qualified in 1.0.0.

## What exists today

| Resource | What it is | Status |
|---|---|---|
| [Amazon EKS guide](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/eks-readme.md) | Scripts and steps that create an EKS cluster and install AI tier on it | Not qualified for production use |
| [v1.0.0 release assets](https://github.com/splunk/splunk-ai-operator/releases/tag/v1.0.0) | Helm charts and Kubernetes manifests for the Splunk AI Operator | These install the **operator only**, not a complete, configured AI tier. |

{: .important }
The GitHub release page shows `helm install` and `kubectl apply` commands as installation options. Those commands install the Splunk AI Operator. They don't deploy models, connect storage, or set up Splunk trust, so they're not a complete installation path on their own.

## If you need AI tier on your own Kubernetes

Contact your Splunk account team with your platform, Kubernetes version, GPU types, and air-gap requirements.

Meanwhile, see [Choose your deployment path](../get-started/choose-your-path.md) for the qualified options.
