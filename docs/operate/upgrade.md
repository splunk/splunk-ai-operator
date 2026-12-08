---
title: Upgrade AI tier
parent: Operate
nav_order: 2
description: "Move to a new AI tier release, and keep Splunk app versions compatible."
---

# Upgrade AI tier

AI tier 1.0.0 is the first release, and it has no defined version-to-version upgrade procedure. The release notes for each new release say how to move to it.

## Before any change

1. Read the [Release notes](../reference/release-notes.md) for the target release.
2. Check the [Compatibility matrix](../reference/compatibility.md): the AI tier, Splunk Enterprise, Splunk AI Assistant, and AI Toolkit versions must match.
3. [Back up](backup-restore.md) cluster state and your configuration file.

## Change the configuration of a running installation

To apply configuration changes, such as a new trusted issuer, a different scale factor, or new workers, edit your configuration file and run the same `install` command again. The installer updates the existing installation in place. It doesn't wipe a cluster whose nodes are Ready.

On an air-gapped installation, mirror any new image tag to your private registry before you change it in the configuration. Otherwise the nodes can't pull it.

## Upgrade Splunk Enterprise or the Splunk apps

Upgrading Splunk Enterprise or Splunk AI Assistant can break the connection to AI tier if the new version isn't supported with your AI tier release. Check the [Compatibility matrix](../reference/compatibility.md) first. See [Known issues](../troubleshoot/known-issues.md) for Splunk Enterprise 10.4.

## Kubernetes versions

On bare metal or VMs, k0s is upgraded only as part of an AI tier release. Don't upgrade k0s on its own.

## Next step

After any change, run [Check the platform](../install/verify.md) and [Verify you get answers](../connect/verify.md).
