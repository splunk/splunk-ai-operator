---
title: Known issues
parent: Troubleshoot
nav_order: 3
description: "Known issues in the current AI tier release, with workarounds."
---

# Known issues

Known issues in AI tier 1.0.0. Check this page and the [Compatibility matrix](../reference/compatibility.md) before you upgrade Splunk Enterprise or the Splunk apps.

## Splunk Enterprise 10.4 isn't supported

**What you see:** after the search head is upgraded to Splunk Enterprise 10.4, Splunk AI Assistant stops getting answers from AI tier. AI tier rejects its requests with 403 (Forbidden) errors.

**Cause:** Splunk Enterprise 10.4 changed the format of the tokens it signs, including the token type and the issuer value. AI tier 1.0.0 doesn't accept the new format.

**What to do:**

- **Not upgraded yet:** keep the search head on Splunk Enterprise 10.2 while you run AI tier 1.0.0.
- **Already upgraded:** choose one of these until an AI tier release supports 10.4. Watch the [Release notes](../reference/release-notes.md).
  - Restore the search head to Splunk Enterprise 10.2 from your pre-upgrade backup.
  - If your policy allows it, switch Splunk AI Assistant to Cloud Connected.
  - Contact [Splunk Support](get-help.md) for help.

## The installer can report success before models are ready

**What you see:** the installer finishes, but the `AIPlatform` resource or model services aren't Ready yet.

**What to do:** wait several minutes, then run [Check the platform](../install/verify.md) again.

## The k0s controller isn't highly available

The k0s cluster has one controller. High-availability settings in the configuration aren't applied in 1.0.0. Back up the controller. See [Back up and restore](../operate/backup-restore.md).

## Changing the GPU type reports models as missing

Models are staged per GPU type. If you change `aiPlatform.defaultAcceleratorType`, stage models for the new type. See [Installation problems](install-issues.md).

## Image tags can change

The `v1.0` application image tags may be updated in place. For controlled environments, mirror images by digest, or to an immutable tag in your registry.
