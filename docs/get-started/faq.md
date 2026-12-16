---
title: Common questions
parent: Get started
nav_order: 5
description: "Short answers to the questions new AI Tier customers ask most."
---

# Common questions

## Is AI Tier the same as Cisco AI POD for Splunk?

No. **AI Tier** is the software. **Cisco AI POD for Splunk** is Cisco hardware (UCS servers with NVIDIA GPUs and OpenShift) that AI Tier is qualified to run on. You can run AI Tier on an AI POD or on your own supported servers. See the [Glossary](../reference/glossary.md).

## Does AI Tier cost extra?

AI Tier software is available at no extra charge to customers with a valid Splunk Enterprise license. You provide and pay for the infrastructure: servers, GPUs, storage, and networking.

## Why is AI Tier on Splunkbase if I install it from GitHub?

[Splunkbase app 9666](https://splunkbase.splunk.com/app/9666) is the AI Tier listing: what it is, the current version, and links to these docs. AI Tier isn't installed like a Splunk app. You download the installer from GitHub and run it against your servers or AI POD. See [Install in 7 steps](install-in-7-steps.md).

## How long does an install take?

Preparation (hardware, network, Splunk changes) usually takes longest. The install itself:

<!-- BEGIN GENERATED: install-time -->

- **First install:** 3 to 7 hours, mostly model download.
- **Repeat install:** 30 to 60 minutes when models are already staged.

<!-- END GENERATED: install-time -->

## Which ports must be open?

See [Network ports](../reference/network-ports.md).

## Do I need GPUs?

Yes, in 1.0.1, including when you bring your own LLM. See [Choose your deployment path](choose-your-path.md#4-splunk-hosted-models-or-your-own-llm).

## Which GPUs are supported?

It depends on the path. See [Hardware and GPU support](../reference/hardware-gpus.md).

## How many servers do I need?

<!-- BEGIN GENERATED: smallest-k0s -->

The smallest supported bare metal or VMs deployment uses a separate installer host plus 1 controller, 1 CPU worker, and GPU workers: 2 for the L40S or H100 option, or 1 with 2 GPUs for the RTX PRO 6000 option.

<!-- END GENERATED: smallest-k0s -->

On a Cisco AI POD, AI Tier needs one qualified AI Tier worker. See [Hardware and GPU support](../reference/hardware-gpus.md).

## Do I need Kubernetes experience?

On bare metal or VMs, the installer builds the Kubernetes cluster for you, so you can install without prior Kubernetes experience. To operate and troubleshoot it, someone on your team needs Kubernetes basics. See [Hardware and infrastructure](plan.md#hardware-and-infrastructure).

## Does AI Tier replace my Splunk search heads or indexers?

No. AI Tier answers AI requests from your existing search head. It doesn't index or store your Splunk data.

## Does AI Tier work in an air-gapped environment?

Yes, with a staging step. Read the [air-gapped requirements](../install/k0s-air-gapped.md#before-you-begin) first, because the 1.0.1 installer host must reach both the internet and the cluster nodes.

## Does AI Tier need the Splunk Operator for Kubernetes?

Only if you deploy the optional in-cluster Splunk for testing (`splunk.enabled: true`). With `splunk.enabled: false`, the installer doesn't install the Splunk Operator or any Splunk instance. Your production Splunk Enterprise doesn't have to run on Kubernetes.

## Which Splunk Enterprise versions work?

See the [Compatibility matrix](../reference/compatibility.md). Splunk Enterprise 10.4 needs AI Tier 1.0.1 or later. Upgrade AI Tier before you upgrade the search head. See [Known issues](../troubleshoot/known-issues.md).

## Where do I report a problem with these docs?

Use **Edit this page on GitHub** at the bottom of any page, or [open an issue](https://github.com/splunk/splunk-ai-operator/issues).
