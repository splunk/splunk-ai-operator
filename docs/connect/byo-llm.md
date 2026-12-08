---
title: Use your own LLM
parent: Connect Splunk
nav_order: 7
description: "Optional: have Splunk AI Assistant use an LLM endpoint you provide, through an AI Toolkit connection."
---

# Use your own LLM

You can have Splunk AI Assistant use an LLM you run or subscribe to, instead of the models hosted in AI tier. You set this up as a custom LLM connection in the AI Toolkit and share it with Splunk AI Assistant.

{: .important }
In 1.0.0, using your own LLM still requires a full AI tier installation, including GPU workers. Other capabilities, such as `apply CDTSM` and the `ai` command with AI tier models, keep using the hosted models. Prompts sent to your LLM go to that endpoint, so check where it runs.

## Before you begin

- AI tier is installed, and you've finished [Verify you get answers](verify.md).
- You have an LLM endpoint that the search head and AI tier can reach.
- The endpoint supports OIDC client-credentials authentication.

## Set it up

1. In the AI Toolkit, create a custom LLM connection to your endpoint with OIDC authentication.
2. Share the connection with Splunk AI Assistant.
3. In Splunk AI Assistant, choose the shared connection as the model.

Detailed steps on help.splunk.com:

- [Use your own LLM with AI tier](https://help.splunk.com/en/?resourceId=ca5b5ec69-49cf-4cb1-ba8e-4cde1e8c0d65)
- [Model Runtime in Splunk AI Assistant](https://help.splunk.com/en/?resourceId=AIAssistant_User_ExternalLLM)

## Next step

Ask Splunk AI Assistant a question again, as in [Verify you get answers](verify.md#splunk-ai-assistant), to confirm it uses your LLM.
