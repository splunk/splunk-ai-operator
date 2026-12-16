---
title: Set up Splunk AI Assistant
parent: Connect Splunk
nav_order: 4
description: "Install Splunk AI Assistant on your search head and point it at AI Tier."
---

# Set up Splunk AI Assistant

## Before you begin

- You've finished [Set up trust with your search head](splunk-enterprise.md).
- You have the AI Assistant endpoint's HTTPS URL from [Find your AI Tier endpoints](endpoints.md).
- You know the [supported Splunk AI Assistant version](../reference/compatibility.md) for this AI Tier release.

## Install the app

1. Download Splunk AI Assistant (`Splunk_AI_Assistant_Cloud.tgz`) from [Splunkbase app 7245](https://splunkbase.splunk.com/app/7245). For an air-gapped search head, download it on a machine with internet access and copy the file over.
2. Install it on your search head the same way you install any Splunk app. For what the app does, see [About Splunk AI Assistant](https://help.splunk.com/en/?resourceId=AIAssistant_User_AboutAIAssistant).

{: .important }
Install the version listed in the [Compatibility matrix](../reference/compatibility.md), not automatically the latest. Each AI Tier release is supported with specific Splunk AI Assistant versions.

## Point the app at AI Tier

1. In Splunk Web, open **Splunk AI Assistant** and go to **Configuration**. The setup page is at `/en-US/app/Splunk_AI_Assistant_Cloud/setup`.
2. If the app asks whether to use Cloud Connected or AI Tier, choose **AI Tier**.
3. Enter the AI Assistant endpoint URL, for example `https://ai-assistant.example.com`, and save.

Don't save a `127.0.0.1` or port-forward URL. The app also calls the endpoint from the search head, where that address points back at Splunk itself.

## Learn more

- [Use Splunk AI Assistant with AI Tier](https://help.splunk.com/en/splunk-enterprise/deploy-splunk-ai/deploy-ai-tier/1.0.0/using-ai-tier) on help.splunk.com.
- [Agent Mode in Splunk AI Assistant](https://help.splunk.com/en/?resourceId=c47ad359d-8339-4aa0-93d0-1a7313283c1d).

## Next step

[Set up the AI Toolkit](ai-toolkit.md).
