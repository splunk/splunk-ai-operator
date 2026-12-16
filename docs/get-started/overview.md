---
title: How AI Tier works
parent: Get started
nav_order: 1
description: "What AI Tier deploys, how Splunk Enterprise uses it, and what you can do with it."
---

# How AI Tier works

AI Tier is a set of AI services that runs in a Kubernetes cluster you own. Your Splunk Enterprise search head keeps running where it is today. The Splunk AI Assistant and AI Toolkit apps on that search head send their AI requests to AI Tier instead of Splunk Cloud.

## What you can do with AI Tier

| Capability | Where you use it | Notes |
|---|---|---|
| Splunk AI Assistant, including Agent Mode | Splunk AI Assistant app | Uses models hosted in AI Tier, or your own LLM. |
| `ai` command | AI Toolkit app | Uses models hosted in AI Tier (Gemma and GPT OSS 20B in 1.0.1). |
| `apply CDTSM` | AI Toolkit app | Runs the Cisco Deep Time Series Model hosted in AI Tier. |
| Bring your own LLM | AI Toolkit connection, shared with Splunk AI Assistant | See [Use your own LLM](../connect/byo-llm.md). |

The AI Toolkit Agents tab and Agent Launchpad aren't supported with AI Tier 1.0.1. For how each app behaves with AI Tier, see [Using AI Tier](https://help.splunk.com/en/splunk-enterprise/deploy-splunk-ai/deploy-ai-tier/1.0.0/using-ai-tier) on help.splunk.com.

## How it fits together

![Analysts use Splunk Web. The Splunk Enterprise search head, with the Splunk AI Assistant and AI Toolkit apps, sends AI requests over HTTPS with a Splunk-signed token to AI Tier on your GPU servers or Cisco AI POD. AI Tier checks each token with Splunk on port 8089 and keeps model weights in your object storage. Prompts and answers stay in your environment.]({{ '/assets/diagrams/overview.svg' | relative_url }})

| Part | What it is |
|---|---|
| AI Assistant endpoint | The HTTPS address that Splunk AI Assistant and analysts' browsers send requests to. |
| AI Toolkit endpoint | The HTTPS address that the AI Toolkit sends `ai` and `apply CDTSM` requests to. |
| Hosted models | The models AI Tier runs on your GPU workers. |
| Object storage | Your S3-compatible bucket for model weights and runtime data. |
| Kubernetes | k0s, which the AI Tier installer sets up on your servers, or OpenShift on a Cisco AI POD. |

The Splunk AI Operator deploys and manages everything in the cluster. For testing, the installer can also deploy a Splunk Enterprise instance in the cluster. Production deployments connect the Splunk Enterprise you already run. For every component and its version, see [Images and bill of materials](../reference/images-bom.md).

## How Splunk and AI Tier trust each other

Splunk Enterprise signs a token for each request. AI Tier checks that token against your Splunk deployment before it answers. To make this work, you tell AI Tier which Splunk issuers to trust and make sure AI Tier can reach Splunk to verify tokens. [Set up trust with your search head](../connect/splunk-enterprise.md) covers the setup.

## Internet access

AI Tier needs the internet only while you install or upgrade it.

| | Internet connected install | Air-gapped install |
|---|---|---|
| **During install and upgrades** | The installer host and the cluster nodes download container images, packages, and model weights. | Only the installer host reaches the internet, for example from a DMZ. It stages everything in your private registry and object storage, then installs the cluster. The nodes never reach the internet. |
| **After install** | Not needed, except when a node pulls an image it doesn't have yet, such as a node you add later. | Not needed. |

Prompts and answers stay between your search head, analysts' browsers, and AI Tier. If you [use your own LLM](../connect/byo-llm.md) hosted elsewhere, prompts go to that LLM. The sites to allow are in [Internet access during install](plan.md#internet-access-during-install), and the connections inside your network are in [Network ports](../reference/network-ports.md).

## What AI Tier is not

- **Not a replacement for your Splunk deployment.** AI Tier doesn't index or store your Splunk data. It answers AI requests from your search head.
- **Not managed by Splunk.** You run the Kubernetes cluster, GPUs, storage, and networking. Splunk supports the AI Tier software.
- **Not required for AI features if you can use Splunk Cloud.** If your security policy allows it, Cloud Connected is simpler to operate. See [Choose between Cloud Connected and AI Tier](https://help.splunk.com/en/splunk-enterprise/deploy-splunk-ai/deploy-ai-tier/1.0.0/choose-between-cloud-connected-and-ai-tier).

## Next step

[Choose your deployment path](choose-your-path.md).
