---
title: Known issues
parent: Troubleshoot
nav_order: 3
description: "Known issues in the current AI Tier release, with workarounds."
---

# Known issues

Known issues in AI Tier 1.0.1. Check this page and the [Compatibility matrix](../reference/compatibility.md) before you upgrade Splunk Enterprise or the Splunk apps.

## Splunk Enterprise 10.4 needs AI Tier 1.0.1

**What you see:** after the search head is upgraded to Splunk Enterprise 10.4, Splunk AI Assistant stops getting answers from AI Tier. AI Tier rejects its requests with 403 (Forbidden) errors.

**Cause:** Splunk Enterprise 10.4 changed the format of the tokens it signs, including the token type and the issuer value. AI Tier 1.0.0 doesn't accept the new format. AI Tier 1.0.1 does.

**What to do:**

- **Not upgraded yet:** [upgrade AI Tier to 1.0.1](../operate/upgrade.md) first, then upgrade the search head.
- **Already upgraded:** [upgrade AI Tier to 1.0.1](../operate/upgrade.md). Then check that `splunk.trustedIssuers` still matches the search head's `issuer_uri`, as described in [Set up trust with your search head](../connect/splunk-enterprise.md).

## The installer can report success before models are ready

**What you see:** the installer finishes, but the `AIPlatform` resource or model services aren't Ready yet.

**What to do:** wait several minutes, then run [Check the platform](../install/verify.md) again.

## The k0s controller isn't highly available

The k0s cluster has one controller. High-availability settings in the configuration aren't applied in 1.0.1. Back up the controller. See [Back up and restore](../operate/backup-restore.md).

## Changing the GPU type reports models as missing

Models are staged per GPU type. If you change `aiPlatform.defaultAcceleratorType`, stage models for the new type. See [Installation problems](install-issues.md).

## Image tags can change

The `v1.0.1` application image tags may be updated in place. For controlled environments, mirror images by digest, or to an immutable tag in your registry.
