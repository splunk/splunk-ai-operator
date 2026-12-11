---
title: Back up and restore
parent: Operate
nav_order: 4
description: "Back up cluster state and configuration, and restore after a failure."
---

# Back up and restore

Back up these items:

| Item | How |
|---|---|
| Your installer configuration file (`my-cluster-config.yaml` or `my-openshift-cluster-config.yaml`) | Keep it in a secrets vault or encrypted storage, because it contains credentials. With it, you can rerun the installer to rebuild AI Tier. |
| Kubernetes cluster state on k0s | [Back up and restore etcd](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/k0s-readme.md#backup-and-restore). The k0s controller isn't highly available, so this backup is your recovery path. |
| Kubernetes cluster state on OpenShift | Your OpenShift cluster's standard backup procedure |
| Model weights and runtime data | Your object storage platform's backup or replication. Keeping the staged models makes a reinstall much faster. |
