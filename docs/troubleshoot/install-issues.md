---
title: Installation problems
parent: Troubleshoot
nav_order: 1
description: "Fixes for the most common validation, install, and model problems."
---

# Installation problems

## Most common problems

| Symptom | Likely cause | Fix |
|---|---|---|
| `validate` reports errors | A required configuration value is missing or wrong | Fix each reported field. See the [Configuration reference](../reference/configuration.md). |
| The installer reports success, but the `AIPlatform` isn't Ready | Model services are still starting | Wait several minutes and check again. See [Check the platform](../install/verify.md). |
| The install stopped partway | A step failed, or the SSH session dropped | Fix the cause in the log, then run the same `install` command again. [Re-run after a partial failure](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/deployment-guide.md#re-run-after-a-partial-failure). |
| The installer can't reach or write to the bucket | Wrong endpoint, bucket name, or credentials, or the bucket isn't reachable from the installer host | Test the bucket from the installer host with [`test_minio_connection.sh`](https://github.com/splunk/splunk-ai-operator/blob/main/tools/artifacts_download_upload_scripts/README.md#7-test_minio_connectionsh). Set `OBJECT_STORE_ACCESS_KEY` and `OBJECT_STORE_SECRET_KEY` first. The script refuses the default `minioadmin` credentials. |
| Models are reported missing after upload | Staging didn't complete, or the bucket path doesn't match | [Models are reported missing after upload](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/troubleshooting.md#models-are-reported-missing-after-upload) |
| Models are missing after changing the GPU type | Models are staged per GPU type | [Switching the accelerator type reports models as missing](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/troubleshooting.md#switching-defaultacceleratortype-from-l40s-to-h100-reports-models-as-missing) |
| Pods stuck in `ImagePullBackOff` | Registry address, credentials, or TLS setting is wrong | Check `images.registry` and `images.registryInsecure`. See the k0s guide's image pull troubleshooting in [k0s-readme.md](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/k0s-readme.md). |
| GPU pods stay `Pending` | GPU drivers or the device plugin aren't working on that node | Check the NVIDIA driver on the node. For air-gapped nodes, see [GPU drivers for offline nodes](../install/k0s-air-gapped.md#gpu-drivers-for-offline-nodes). |

## Full symptom lists

- [k0s installer troubleshooting](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/troubleshooting.md)
- [OpenShift troubleshooting](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/openshift-troubleshooting.md)

Still stuck? [Collect a support bundle and get help](index.md#collect-a-support-bundle).
