---
title: Home
nav_order: 1
description: "Splunk AI Tier runs Splunk AI capabilities on infrastructure you control, including air-gapped sites."
permalink: /
---

# Splunk AI Tier

Splunk AI Tier runs supported Splunk AI capabilities on infrastructure you control: your own GPU servers or a Cisco AI POD for Splunk, including air-gapped sites. Your Splunk Enterprise search head sends AI requests to AI Tier instead of to Splunk Cloud, so prompts and model execution stay in your environment. See [Internet access](get-started/overview.md#internet-access).

With AI Tier you can use:

- **Splunk AI Assistant**, including Agent Mode.
- The **AI Toolkit `ai` command** with models hosted in AI Tier.
- The **Cisco Deep Time Series Model** through `apply CDTSM` in the AI Toolkit.
- **Your own LLM**, through an AI Toolkit connection that Splunk AI Assistant can use.

<!-- BEGIN GENERATED: release-banner -->

{: .note }
These docs cover **Splunk AI Tier 1.0.1**, released December 9, 2026. See [Release notes](reference/release-notes.md) and the [Compatibility matrix](reference/compatibility.md).

<!-- END GENERATED: release-banner -->

## Start here

| If you are... | Go to |
|---|---|
| New to AI Tier and want to know what it is | [How AI Tier works](get-started/overview.md) |
| Deciding whether AI Tier fits, and which setup you need | [Choose your deployment path](get-started/choose-your-path.md) |
| Getting hardware, network, and people ready | [Plan your deployment](get-started/plan.md) |
| Ready to install | [Install in 7 steps](get-started/install-in-7-steps.md) |
| Already installed and connecting Splunk | [Connect Splunk](connect/index.md) |
| Running AI Tier day to day | [Operate](operate/index.md) |
| Stuck | [Troubleshoot](troubleshoot/index.md) |

## Choose your path

Every installation follows one of these paths. Each path page has only the steps that apply to it.

| Your infrastructure | Internet access from the cluster | Install guide |
|---|---|---|
| Cisco AI POD for Splunk (OpenShift) | Yes or no | [Install on Cisco AI POD](install/ai-pod-openshift.md) |
| Linux servers or VMs with NVIDIA GPUs, no Kubernetes yet | Yes | [Install on bare metal or VMs (internet connected)](install/k0s-connected.md) |
| Linux servers or VMs with NVIDIA GPUs, no Kubernetes yet | No (air-gapped) | [Install on bare metal or VMs (air-gapped)](install/k0s-air-gapped.md) |
| An existing Kubernetes cluster such as Amazon EKS | n/a | [Other Kubernetes platforms](install/other-kubernetes.md) (not qualified in this release) |

Not sure? [Choose your deployment path](get-started/choose-your-path.md) walks through the decision.

## Common tasks

- [Check hardware and GPU support](reference/hardware-gpus.md)
- [Open the required network ports](reference/network-ports.md)
- [Find your AI Tier endpoints](connect/endpoints.md)
- [Set up trust with your search head](connect/splunk-enterprise.md)
- [Use your own LLM](connect/byo-llm.md)
- [Put AI Tier behind your load balancer](connect/load-balancer.md)
- [Check what's supported](reference/compatibility.md)
- [Known issues](troubleshoot/known-issues.md)

## Where the AI Tier docs live

This site is the home of the AI Tier documentation. It's built from the [`docs/` folder of the splunk-ai-operator repository](https://github.com/splunk/splunk-ai-operator/tree/main/docs), so it changes with the product. A few steps still link to detailed guides on GitHub. Each one says which section to read and where to come back.

- [help.splunk.com](https://help.splunk.com/en/splunk-enterprise/deploy-splunk-ai/deploy-ai-tier) has the AI Tier overview, the comparison with Cloud Connected, and how Splunk AI Assistant and the AI Toolkit behave with AI Tier. It links here for installation and operations.
- [Splunkbase app 9666](https://splunkbase.splunk.com/app/9666) is the AI Tier listing. It links here.

## Get help

Start with [Troubleshoot](troubleshoot/index.md). To open a case, see [Get help](troubleshoot/get-help.md).
