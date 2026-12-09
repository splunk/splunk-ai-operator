---
title: How AI tier works
parent: Get started
nav_order: 1
description: "What AI tier deploys, how Splunk Enterprise uses it, and what you can do with it."
---

# How AI tier works

AI tier is a set of AI services that runs in a Kubernetes cluster you own. Your Splunk Enterprise search head keeps running where it is today. The Splunk AI Assistant and AI Toolkit apps on that search head send their AI requests to AI tier instead of Splunk Cloud.

## What you can do with AI tier

| Capability | Where you use it | Notes |
|---|---|---|
| Splunk AI Assistant, including Agent Mode | Splunk AI Assistant app | Uses models hosted in AI tier, or your own LLM. |
| `ai` command | AI Toolkit app | Uses models hosted in AI tier (Gemma and GPT OSS 20B in 1.0.0). |
| `apply CDTSM` | AI Toolkit app | Runs the Cisco Deep Time Series Model hosted in AI tier. |
| Bring your own LLM | AI Toolkit connection, shared with Splunk AI Assistant | See [Use your own LLM](../connect/byo-llm.md). |

The AI Toolkit Agents tab and Agent Launchpad aren't supported with AI tier 1.0.0. For how each app behaves with AI tier, see [Using AI tier](https://help.splunk.com/en/splunk-enterprise/deploy-splunk-ai/deploy-ai-tier/1.0.0/using-ai-tier) on help.splunk.com.

## What gets deployed

```mermaid
flowchart LR
  browser["Analyst's browser"] -->|Splunk Web| sh["Splunk Enterprise search head<br/>Splunk AI Assistant app<br/>AI Toolkit app"]
  browser -.->|HTTPS| saia
  sh -->|HTTPS with a Splunk-signed token| saia
  sh -->|HTTPS with a Splunk-signed token| slim
  subgraph tier["AI tier (your Kubernetes cluster)"]
    op["Splunk AI Operator"]
    saia["SAIA API"]
    slim["SLIM service"]
    ray["Models on GPU workers (Ray Serve)"]
    vdb[("Vector database")]
    saia --> ray
    slim --> ray
    saia --> vdb
  end
  ray --> s3[("S3-compatible object storage")]
  saia -.->|checks the token against Splunk| sh
```

| Component | What it does |
|---|---|
| Kubernetes | Either k0s, which the AI tier installer sets up on your servers, or OpenShift on a Cisco AI POD. |
| Splunk AI Operator | Kubernetes operator that deploys and manages AI tier through an `AIPlatform` custom resource. |
| SAIA API | Serves Splunk AI Assistant requests. This is the **AI Assistant endpoint**. |
| SLIM service | Serves AI Toolkit requests such as the `ai` command. This is the **AI Toolkit endpoint**. |
| Models (Ray Serve) | Hosted models on your GPU workers, run by KubeRay and Ray Serve. |
| Vector database | Weaviate, used for retrieval by Splunk AI Assistant. |
| Object storage | Your S3-compatible bucket for model weights and runtime data. |
| In-cluster Splunk (optional) | A Splunk Enterprise instance run by the Splunk Operator for Kubernetes, for testing. Production deployments connect the Splunk Enterprise you already run. |

Supporting components include cert-manager, KubeRay, the NVIDIA device plugin or GPU Operator, and OpenTelemetry and Fluent Bit. Exact versions are in [Images and bill of materials](../reference/images-bom.md).

## How Splunk and AI tier trust each other

Splunk Enterprise signs a token for each request. AI tier checks that token against your Splunk deployment before it answers. To make this work, you tell AI tier which Splunk issuers to trust and make sure AI tier can reach Splunk to verify tokens. [Set up trust with your search head](../connect/splunk-enterprise.md) covers the setup.

## What leaves your environment

| When | What | Where to |
|---|---|---|
| Connected install | Container images, packages, Kubernetes components, and model weights are downloaded | The sites listed in [Internet access during install](plan.md#internet-access-during-install) |
| Air-gapped install | The installer host downloads the same content, then moves it inside | Your private registry and object storage |
| Normal use | Prompts and answers stay between your search head, analysts' browsers, and your AI tier cluster | Nowhere outside your environment, unless you [use your own LLM](../connect/byo-llm.md) hosted elsewhere |
| Telemetry | OpenTelemetry and Fluent Bit run in the cluster | Only to the optional in-cluster Splunk, if you deploy it. Sending telemetry to an external Splunk deployment isn't supported in 1.0.0. |

## What AI tier is not

- **Not a replacement for your Splunk deployment.** AI tier doesn't index or store your Splunk data. It answers AI requests from your search head.
- **Not managed by Splunk.** You run the Kubernetes cluster, GPUs, storage, and networking. Splunk supports the AI tier software.
- **Not required for AI features if you can use Splunk Cloud.** If your security policy allows it, Cloud Connected is simpler to operate. See [Choose between Cloud Connected and AI tier](https://help.splunk.com/en/splunk-enterprise/deploy-splunk-ai/deploy-ai-tier/1.0.0/choose-between-cloud-connected-and-ai-tier).

## Next step

[Choose your deployment path](choose-your-path.md).
