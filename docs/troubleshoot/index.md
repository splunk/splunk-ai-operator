---
title: Troubleshoot
nav_order: 6
has_children: true
description: "Start here when something goes wrong: symptoms, status, logs, support bundle, and help."
---

# Troubleshoot

Start with the symptom. If that doesn't solve it, collect information and get help.

## Look up the symptom

| Symptom | Page |
|---|---|
| Splunk AI Assistant or the AI Toolkit gives errors such as 401, 403, or "issuer not allowed", or can't reach AI Tier | [Splunk connection problems](splunk-connection.md) |
| Something broke after you upgraded Splunk Enterprise or an app | [Known issues](known-issues.md) |
| Validation or install fails, pods don't start, or models are missing | [Installation problems](install-issues.md) |

## Check what's running

These need cluster access, so the platform team usually runs them. On OpenShift, use `oc`.

```bash
kubectl get nodes
kubectl get aiplatform -n ai-platform
kubectl get pods --all-namespaces | grep -v -E 'Running|Completed'
```

On k0s, `./k0s_cluster_with_stack.sh verify-pods` runs a combined check. See [Check the platform](../install/verify.md).

## Read the installer log

On k0s, the installer writes its log on the installer host, under `tools/ai-tier-cluster-setup/logs/`:

```bash
tail -n 200 tools/ai-tier-cluster-setup/logs/k0s-install-*.log
```

## Collect a support bundle

Collect a support bundle before you open a case. From `tools/ai-tier-cluster-setup` on the installer host:

```bash
# Bare metal or VMs (k0s)
CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh diagnose

# Cisco AI POD (OpenShift)
CONFIG_FILE=./my-openshift-cluster-config.yaml ./openshift_with_stack.sh diagnose
```

The bundle is a `.tar.gz` file in the installer's `logs` folder, named `splunk-ai-diagnose-<date-time>.tar.gz`. It contains installer logs, node, pod, and service state, recent events, pod logs, the AI Tier custom resources, and your configuration file. Object storage credentials, Hugging Face tokens, and password fields in the configuration are replaced with `<REDACTED>`. Check the bundle for anything else you don't want to share before you send it.

The bundle collects cluster state only if the cluster is reachable. Otherwise it includes the installer logs and configuration.

## Get help

See [Get help](get-help.md).
