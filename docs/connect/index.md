---
title: Connect Splunk
nav_order: 4
has_children: true
description: "Steps 6 and 7: connect your Splunk Enterprise search head and apps to AI tier, then verify."
---

# Connect Splunk

This section covers steps 6 and 7 of [Install in 7 steps](../get-started/install-in-7-steps.md). Start when the [platform checks](../install/verify.md) pass. Do these in order:

1. [Find your AI tier endpoints](endpoints.md), and give them an HTTPS address. For production, that usually means [putting AI tier behind your load balancer](load-balancer.md).
2. [Set up trust with your search head](splunk-enterprise.md), so AI tier accepts requests from your Splunk Enterprise.
3. [Set up Splunk AI Assistant](ai-assistant.md).
4. [Set up the AI Toolkit](ai-toolkit.md).
5. [Verify you get answers](verify.md). This is step 7.

Optional: [Use your own LLM](byo-llm.md) instead of, or as well as, the models hosted in AI tier.

Who does what: steps 1 and 2 need the platform team (cluster access) and your network team (load balancer and certificate). Steps 2 to 5 need a Splunk admin.
