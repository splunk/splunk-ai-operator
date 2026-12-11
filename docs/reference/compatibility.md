---
title: Compatibility matrix
parent: Reference
nav_order: 1
description: "Supported Splunk Enterprise, Splunk app, Kubernetes, and operating system versions."
---

# Compatibility matrix

<!-- BEGIN GENERATED: release-line -->

Current release: **AI Tier 1.0.1**, released December 9, 2026.

<!-- END GENERATED: release-line -->

Combinations not listed here aren't qualified.

## Splunk Enterprise and apps

<!-- BEGIN GENERATED: compat-splunk -->

| Component | Bare metal or VMs (k0s) | Cisco AI POD (OpenShift) | Notes |
|---|---|---|---|
| Splunk Enterprise | 10.2 or 10.4 | 10.2 or 10.4 | 10.4 needs AI Tier 1.0.1 or later. See [Known issues](../troubleshoot/known-issues.md). |
| [Splunk AI Assistant](https://splunkbase.splunk.com/app/7245) | 2.3.6 or 2.4 | 2.3.6 or 2.4 |  |
| [Splunk AI Toolkit](https://splunkbase.splunk.com/app/2890) | 6.1.0 or later | 6.1.0 |  |

<!-- END GENERATED: compat-splunk -->

## Platforms

<!-- BEGIN GENERATED: compat-platforms -->

| Deployment path | Kubernetes | Installer host OS | Node OS | Status |
|---|---|---|---|---|
| Bare metal or VMs (k0s, installed by AI Tier) | k0s v1.36.1 (validated) | RHEL 9.8 or RHEL 10.2 (x86_64) | RHEL 9.8, RHEL 10.2, or Ubuntu 24.04 | Supported |
| Cisco AI POD for Splunk (OpenShift) | OpenShift Container Platform 4.21.x | RHEL 9.8 or RHEL 10.2; macOS 26.5.2 for internet connected installs only | RHCOS 9.6 | Supported |
| Amazon EKS and other existing Kubernetes | Not qualified | n/a | n/a | Not qualified in 1.0.1 |

<!-- END GENERATED: compat-platforms -->

## Operating systems (bare metal or VMs)

<!-- BEGIN GENERATED: os-matrix -->

| Mode | Installer host | Cluster nodes | Also needed |
|---|---|---|---|
| Internet connected | RHEL 9.8 or RHEL 10.2 | RHEL 9.8, RHEL 10.2, or Ubuntu 24.04 | SSH from the installer to every node; outbound internet on installer and nodes |
| Air-gapped, RHEL 9.8 nodes | RHEL 9.8 | RHEL 9.8 | Installer has internet and SSH to nodes; `createrepo_c` on the installer |
| Air-gapped, RHEL 10.2 nodes | RHEL 10.2 | RHEL 10.2 | As above, plus the `kernel-modules-extra` closure |
| Air-gapped, Ubuntu 24.04 nodes | RHEL 9.8 | Ubuntu 24.04 | As above, plus Podman or Docker on the installer for the `.deb` closure |

<!-- END GENERATED: os-matrix -->

## GPUs

See [Hardware and GPU support](hardware-gpus.md).

## Machine-readable version

GitHub releases include a `compatibility-matrix.yaml` asset. See [Releases](https://github.com/splunk/splunk-ai-operator/releases) on GitHub.
