---
title: Upgrade AI Tier
parent: Operate
nav_order: 2
description: "Move to a new AI Tier release, and keep Splunk app versions compatible."
---

# Upgrade AI Tier

Each release's [Release notes](../reference/release-notes.md) say how to move to it. To move from 1.0.0 to 1.0.1, follow [Upgrade from 1.0.0 to 1.0.1](#upgrade-from-100-to-101).

## Before any change

1. Read the [Release notes](../reference/release-notes.md) for the target release.
2. Check the [Compatibility matrix](../reference/compatibility.md): the AI Tier, Splunk Enterprise, Splunk AI Assistant, and AI Toolkit versions must match.
3. [Back up](backup-restore.md) cluster state and your configuration file.

## Upgrade from 1.0.0 to 1.0.1

AI Tier 1.0.1 is a maintenance release. It has no new services and no breaking changes, so you upgrade by pointing your existing configuration at the 1.0.1 images and running the installer again.

1. Do the steps in [Before any change](#before-any-change).
2. Get the 1.0.1 installer on the installer host:

   ```bash
   git clone -b release/v1.0.1 --single-branch https://github.com/splunk/splunk-ai-operator.git splunk-ai-operator-1.0.1
   cd splunk-ai-operator-1.0.1/tools/ai-tier-cluster-setup
   ```

3. Copy in the configuration file from your 1.0.0 install, and change these image tags from `v1.0` to `v1.0.1`:

   | Setting | 1.0.1 image |
   |---|---|
   | `images.operator.image` | `splunk-ai-operator:v1.0.1` |
   | `images.ray.headImage`, `images.ray.workerImage` | `ai-tier-ray-head:v1.0.1`, `ai-tier-ray-worker:v1.0.1` |
   | `images.saia.apiImage`, `images.saia.apiV2Image`, `images.saia.dataLoaderImage` | `ai-tier-saia-api:v1.0.1`, `ai-tier-saia-api-v2:v1.0.1`, `ai-tier-saia-data-loader:v1.0.1` |
   | `images.slim.apiImage` | `ai-tier-slim-service:v1.0.1` |

   Keep your registry prefix if you use one. Leave the other settings as they are.

4. **Air-gapped only:** copy the 1.0.1 images into your private registry first, as in [Mirror container images](../install/k0s-air-gapped.md#mirror-container-images). Otherwise the nodes can't pull them.
5. Run the same validate and install commands you used for 1.0.0:
   - Bare metal or VMs: [Validate and install](../install/k0s-connected.md#step-5-validate-and-install).
   - Cisco AI POD: [Validate and install](../install/ai-pod-openshift.md#step-5-validate-and-install).

   The installer updates the running installation in place. If it asks whether to download model weights, answer **no**: the models from your 1.0.0 install are already in your bucket.
6. Run [Check the platform](../install/verify.md) and [Verify you get answers](../connect/verify.md).

After AI Tier is on 1.0.1, you can upgrade the search head to Splunk Enterprise 10.4 or Splunk AI Assistant to 2.4. See the [Compatibility matrix](../reference/compatibility.md).

## Change the configuration of a running installation

To apply configuration changes, such as a new trusted issuer, a different scale factor, or new workers, edit your configuration file and run the same `install` command again. The installer updates the existing installation in place. It doesn't wipe a cluster whose nodes are Ready.

On an air-gapped installation, mirror any new image tag to your private registry before you change it in the configuration. Otherwise the nodes can't pull it.

## Upgrade Splunk Enterprise or the Splunk apps

Upgrading Splunk Enterprise or Splunk AI Assistant can break the connection to AI Tier if the new version isn't supported with your AI Tier release. Check the [Compatibility matrix](../reference/compatibility.md) first. Splunk Enterprise 10.4 needs AI Tier 1.0.1 or later, so upgrade AI Tier first.

## Kubernetes versions

On bare metal or VMs, k0s is upgraded only as part of an AI Tier release. Don't upgrade k0s on its own.

## Next step

After any change, run [Check the platform](../install/verify.md) and [Verify you get answers](../connect/verify.md).
