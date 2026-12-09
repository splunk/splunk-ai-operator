---
title: Choose your deployment path
parent: Get started
nav_order: 2
description: "Pick the install path that matches your infrastructure, connectivity, and model choice."
---

# Choose your deployment path

Answer four questions. Your answers point to exactly one install guide, and you can skip every page that doesn't apply to you.

```mermaid
flowchart TD
  q0{"Can you send AI requests<br/>to Splunk Cloud?"} -->|Yes| cc["Consider Cloud Connected<br/>(help.splunk.com)"]
  q0 -->|No, or you prefer on-premises| q1{"Do you have a<br/>Cisco AI POD for Splunk?"}
  q1 -->|Yes| pod["Install on Cisco AI POD<br/>(connected or air-gapped)"]
  q1 -->|No| q2{"Do you want AI tier to use an<br/>existing Kubernetes cluster?"}
  q2 -->|Yes| other["Other Kubernetes platforms<br/>(not qualified in 1.0.0)"]
  q2 -->|No, use Linux servers or VMs| q3{"Can the cluster nodes<br/>reach the internet?"}
  q3 -->|Yes| k0sc["Install on bare metal or VMs<br/>(connected)"]
  q3 -->|No| k0sa["Install on bare metal or VMs<br/>(air-gapped)"]
```

## 1. Cloud Connected or AI tier?

Both options give Splunk Enterprise the same Splunk AI Assistant experience. The difference is where the AI runs.

- **Cloud Connected:** Splunk Cloud runs the AI services. Nothing to install, but your search head must reach Splunk Cloud and your policy must allow sending requests there.
- **AI tier:** you run the AI services on your own Kubernetes cluster and GPUs. Choose it for data residency, regulatory, or disconnected (air-gapped) requirements.

Details: [Choose between Cloud Connected and AI tier](https://help.splunk.com/en/splunk-enterprise/deploy-splunk-ai/deploy-ai-tier/1.0.0/choose-between-cloud-connected-and-ai-tier) on help.splunk.com.

## 2. Which infrastructure?

| Path | Choose it when | What the installer does |
|---|---|---|
| **Cisco AI POD for Splunk** | You bought, or plan to buy, the Cisco AI POD hardware. | Installs AI tier on the AI POD's OpenShift cluster. |
| **Bare metal or VMs** | You have Linux servers or VMs with supported NVIDIA GPUs and no Kubernetes cluster for AI tier. | Builds a k0s Kubernetes cluster on your servers, then installs AI tier on it. You don't need Kubernetes experience to start, but you do need it to operate the cluster. |
| **Other Kubernetes** | You want AI tier on an existing cluster such as Amazon EKS. | Not [qualified](../reference/glossary.md#qualified) in 1.0.0. See [Other Kubernetes platforms](../install/other-kubernetes.md). |

Supported GPUs differ by path. Check [Hardware and GPU support](../reference/hardware-gpus.md) before you order hardware.

## 3. Connected or air-gapped?

| Mode | What it means in 1.0.0 |
|---|---|
| **Connected** | The installer host and the cluster nodes download images, packages, and models from the internet during install. |
| **Air-gapped** | The cluster nodes have no internet access. An installer host with internet access stages everything, pushes images to your private registry, and installs over SSH. |

{: .important }
In 1.0.0, the air-gapped installer host needs **both** internet access and SSH access to the cluster nodes. If your policy forbids any host from bridging the two networks, read [Air-gapped requirements](../install/k0s-air-gapped.md#before-you-begin) before you plan further.

## 4. Splunk-hosted models or your own LLM?

| Option | What you get | GPUs needed? |
|---|---|---|
| **Models hosted in AI tier** (default) | AI tier runs the supported models on your GPUs. All capabilities work, including `ai` and `apply CDTSM`. | Yes |
| **Your own LLM** | Splunk AI Assistant uses an LLM endpoint you provide, through an AI Toolkit connection. | Yes, in 1.0.0. Your own LLM is set up on top of a full AI tier installation. |

See [Use your own LLM](../connect/byo-llm.md).

## Your path at a glance

| Path | Install guide |
|---|---|
| Cisco AI POD, connected or air-gapped | [Install on Cisco AI POD](../install/ai-pod-openshift.md) |
| Bare metal or VMs, connected | [Install on bare metal or VMs (connected)](../install/k0s-connected.md) |
| Bare metal or VMs, air-gapped | [Install on bare metal or VMs (air-gapped)](../install/k0s-air-gapped.md) |

How long the install itself takes, once preparation is done:

<!-- BEGIN GENERATED: install-time -->
- **First install:** 3 to 7 hours, mostly model download.
- **Repeat install:** 30 to 60 minutes when models are already staged.
<!-- END GENERATED: install-time -->

Air-gapped sites also need time to stage images and models on the installer host.

## Next step

[Plan your deployment](plan.md).
