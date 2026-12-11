---
title: Set up the AI Toolkit
parent: Connect Splunk
nav_order: 5
description: "Connect the AI Toolkit to AI Tier to use the ai command and apply CDTSM."
---

# Set up the AI Toolkit

The AI Toolkit uses AI Tier for two things. The `ai` command runs with the models hosted in AI Tier, and `apply CDTSM` runs the Cisco Deep Time Series Model.

## Before you begin

- You've finished [Set up trust with your search head](splunk-enterprise.md).
- You have the AI Toolkit endpoint's HTTPS URL from [Find your AI Tier endpoints](endpoints.md). It ends in `/tenant/slim-api/v1alpha1`.
- You know the [supported AI Toolkit version](../reference/compatibility.md).

## Install the app

Install the AI Toolkit from [Splunkbase app 2890](https://splunkbase.splunk.com/app/2890) on the search head. You don't need Splunk AI Assistant installed for the AI Toolkit to work.

## Save the AI Tier endpoint

This step makes `apply CDTSM` work.

1. In Splunk Web, open **Splunk AI Toolkit** and go to **Connections**.
2. Click **+ Connection**, and under **Endpoint** choose **Splunk AI Tier**.
3. Read the **Overview** and **Getting started** screens, then click **Next**.
4. On **Enter AI Tier endpoint**, enter the AI Toolkit endpoint URL and click **Complete setup**.

Saving checks only the URL's format. A wrong or unreachable address shows up later, when you create the LLM connection or run a search.

## Create the AI Tier LLM connection

This step makes the `ai` command work.

1. In **Connections**, click **+ Connection**, then **LLM**, then **Splunk AI Tier LLM**.
2. Pick a model and save. AI Tier 1.0.1 hosts two models:

   | Model | ID |
   |---|---|
   | OpenAI GPT-OSS 20B | `gpt_oss_20b` |
   | Gemma 4 31B | `gemma4_31b_it` |

Saving this connection is the first call to AI Tier. If it fails, see [Splunk connection problems](../troubleshoot/splunk-connection.md).

## What works with AI Tier 1.0.1

| AI Toolkit feature | With AI Tier |
|---|---|
| `ai` command with AI Tier models | Supported |
| `apply CDTSM` | Supported |
| Custom LLM connection shared with Splunk AI Assistant | Supported. See [Use your own LLM](byo-llm.md). |
| Agents tab and Agent Launchpad | Not supported in 1.0.1 |

## Learn more

- [About the ai command](https://help.splunk.com/en/?resourceId=MLApp_User_Aboutaicommand)
- [Connections in the AI Toolkit](https://help.splunk.com/en/?resourceId=cf6aec855-992a-4f5c-bded-7196734917e1)
- [Cisco Deep Time Series Model](https://help.splunk.com/en/?resourceId=c518252ce-c244-491b-a67d-e5304f84b094)

## Next step

[Verify you get answers](verify.md).
