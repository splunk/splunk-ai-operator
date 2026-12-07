---
title: Install in 7 steps
parent: Get started
nav_order: 4
description: "The whole installation on one page. Each step links to the detail for your path."
---

# Install in 7 steps

This page is the map of the whole installation. Follow only your column. Steps 1 and 2 are planning and can happen weeks before install day.

| Step | Bare metal or VMs (k0s) | Cisco AI POD (OpenShift) | Who |
|---|---|---|---|
| 1. Choose your path | [Choose your deployment path](choose-your-path.md) | Same | Architect |
| 2. Prepare | [Plan your deployment](plan.md) | Same | Platform, network, storage, Splunk teams |
| 3. Get the installer | [Connected](../install/k0s-connected.md#step-3-get-the-installer) or [air-gapped, with staging](../install/k0s-air-gapped.md#step-3-get-the-installer-and-stage-content) | [AI POD](../install/ai-pod-openshift.md#step-3-get-the-installer) | Platform team |
| 4. Configure | [Connected](../install/k0s-connected.md#step-4-configure) or [air-gapped](../install/k0s-air-gapped.md#step-4-configure) | [AI POD](../install/ai-pod-openshift.md#step-4-configure) | Platform team |
| 5. Validate, install, and check | [Connected](../install/k0s-connected.md#step-5-validate-and-install) or [air-gapped](../install/k0s-air-gapped.md#step-5-validate-and-install), then [Check the platform](../install/verify.md) | [AI POD](../install/ai-pod-openshift.md#step-5-validate-and-install), then [Check the platform](../install/verify.md) | Platform team |
| 6. Connect Splunk | [Connect Splunk](../connect/index.md) | Same | Platform, network, and Splunk teams |
| 7. Verify you get answers | [Verify you get answers](../connect/verify.md) | Same | Splunk admin |

## What happens in each step

1. **Choose your path.** Cisco AI POD or your own servers, connected or air-gapped, hosted models or your own LLM.
2. **Prepare.** Get hardware, operating systems, object storage, network ports, a load balancer and certificate, and an installer host ready. Each item on the checklist has an owner.
3. **Get the installer.** Download the AI tier installer from GitHub. Air-gapped sites also stage container images and models in this step.
4. **Configure.** Copy the configuration template for your path and fill in your nodes, storage, GPU type, and registry.
5. **Validate, install, and check.** Run the validation and fix what it reports. Run the install and watch the log, then check the platform is healthy. The first install takes several hours, mostly to download models.
6. **Connect Splunk.** Find the AI tier endpoints and give them HTTPS. Set up trust with your search head, then set up Splunk AI Assistant and the AI Toolkit.
7. **Verify you get answers.** Ask Splunk AI Assistant a question and run an `ai` search.

If a step fails, start at [Troubleshoot](../troubleshoot/index.md).

## Next step

Step 1: [Choose your deployment path](choose-your-path.md), if you haven't yet. Otherwise go to your install guide in the [Install](../install/index.md) section.
