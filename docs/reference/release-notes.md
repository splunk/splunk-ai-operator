---
title: Release notes
parent: Reference
nav_order: 7
description: "What's new, changed, and fixed in each AI Tier release."
---

# Release notes

## AI Tier 1.0.1

Released December 9, 2026. A maintenance release on 1.0.0, with no new services and no breaking changes.

### New and changed

- **Splunk Enterprise 10.4** is supported. AI Tier 1.0.1 accepts the token format that Splunk Enterprise 10.4 signs. This resolves the 1.0.0 [known issue](../troubleshoot/known-issues.md#splunk-enterprise-104-needs-ai-tier-101).
- **Splunk AI Assistant 2.4** is supported, in addition to 2.3.6.
- **NVIDIA RTX PRO 6000 Blackwell on bare metal or VMs (k0s)** is supported on every node operating system the k0s path supports: RHEL 9.8, RHEL 10.2, and Ubuntu 24.04. Use one GPU worker with 2 GPUs. On Cisco AI POD, RTX PRO 6000 support is unchanged. See [Hardware and GPU support](hardware-gpus.md).
- **Security fixes** in the AI Tier container images, including the Splunk AI Assistant service and the AI Toolkit (SLIM) service. All AI Tier images use the `v1.0.1` tag. See [Images and bill of materials](images-bom.md).

### Install or upgrade

- **New installs:** clone the `release/v1.0.1` branch, as each install guide shows.
- **Upgrading from 1.0.0:** see [Upgrade from 1.0.0 to 1.0.1](../operate/upgrade.md#upgrade-from-100-to-101).

### Compatibility

See the [Compatibility matrix](compatibility.md).

## AI Tier 1.0.0

Generally available September 2, 2026. The first generally available release of AI Tier.

### New

- Supported Splunk AI Assistant functionality on AI Tier, including Agent Mode.
- The AI Toolkit `ai` command with models hosted in AI Tier.
- The `apply CDTSM` command with the Cisco Deep Time Series Model hosted in AI Tier.
- Custom LLM connections in the AI Toolkit that Splunk AI Assistant can use for inference.
- Installation on bare metal or VMs (k0s), internet connected or air-gapped, and on Cisco AI POD for Splunk (OpenShift 4.21).

### Compatibility

See the [Compatibility matrix](compatibility.md).

### Known issues

See [Known issues](../troubleshoot/known-issues.md).

### Assets

[GitHub release v1.0.0](https://github.com/splunk/splunk-ai-operator/releases/tag/v1.0.0): Helm charts, manifests, BOM, SBOM, and `compatibility-matrix.yaml`.
