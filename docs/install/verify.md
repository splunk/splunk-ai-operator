---
title: Check the platform
parent: Install
nav_order: 5
description: "End of step 5: confirm the cluster and AI Tier are healthy before you connect Splunk."
---

# Check the platform

Run these checks at the end of step 5, after the install finishes and before you [connect Splunk](../connect/index.md). They need cluster access, so the platform team usually runs them. On OpenShift, use `oc` instead of `kubectl`.

## Point kubectl at the cluster

On k0s, the installer writes a kubeconfig on the installer host, named after your cluster:

```bash
export KUBECONFIG=~/.kube/k0s-<your-cluster-name>
```

## Run the checks

```bash
kubectl get nodes                       # every node is Ready
kubectl get aiplatform -n ai-platform   # the AIPlatform resource is Ready
kubectl get pods --all-namespaces       # no pods in CrashLoopBackOff or Pending
```

On k0s, the installer also has a combined check. Run it from `tools/ai-tier-cluster-setup`:

```bash
CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh verify-pods
```

{: .important }
Model services can take several minutes to become ready after the installer finishes. If the `AIPlatform` isn't Ready yet, wait and check again before you troubleshoot.

For more checks, see the [post-install sanity checklist](https://github.com/splunk/splunk-ai-operator/blob/main/tools/ai-tier-cluster-setup/SANITY_TEST_CHECKLIST.md). On OpenShift, also see [Verify and access the deployment](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/openshift-readme.md#verify-and-access-the-deployment).

If a check fails, see [Installation problems](../troubleshoot/install-issues.md).

## Next step

Step 6: [Connect Splunk](../connect/index.md).
