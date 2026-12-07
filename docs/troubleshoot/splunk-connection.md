---
title: Splunk connection problems
parent: Troubleshoot
nav_order: 2
description: "Fixes when Splunk AI Assistant or the AI Toolkit can't use AI tier."
---

# Splunk connection problems

| Symptom | Likely cause | Fix |
|---|---|---|
| "Issuer not allowed" | AI tier doesn't list your search head's issuer as trusted | Add the issuer. See [Set up trust with your search head](../connect/splunk-enterprise.md). |
| 401 Unauthorized, or a token signing key error | AI tier can't fetch or match your search head's signing keys | Check that AI tier can reach the search head, and that the issuer matches. |
| 403 Forbidden after upgrading Splunk Enterprise | The token format changed in the new Splunk version | See [Known issues](known-issues.md). |
| Browser console shows a mixed-content error | Splunk Web uses HTTPS and the AI tier endpoint uses HTTP | Give AI tier an HTTPS address. See [Give AI tier an HTTPS address](../connect/endpoints.md#give-ai-tier-an-https-address). |
| Splunk AI Assistant can't reach the endpoint | Wrong address, or a firewall blocks the path | Check the address and the [network ports](../reference/network-ports.md). |
| The chat window stacks messages or won't scroll | Splunk AI Assistant version issue | Install the [certified Splunk AI Assistant version](../reference/compatibility.md). |

The commands for each fix are in [External Splunk integration](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/external-splunk-integration.md). That guide names each section after the error it fixes.
