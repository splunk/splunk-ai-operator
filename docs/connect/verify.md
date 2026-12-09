---
title: Verify you get answers
parent: Connect Splunk
nav_order: 6
description: "Step 7: confirm Splunk AI Assistant and the AI Toolkit get answers from AI tier."
---

# Verify you get answers

This is step 7 of [Install in 7 steps](../get-started/install-in-7-steps.md). Do it after you've set up Splunk AI Assistant and the AI Toolkit.

## Splunk AI Assistant

Open Splunk AI Assistant in Splunk Web and ask a question, for example "Show me the top 10 sourcetypes by event count." An answer with SPL means the whole path works: browser, search head, AI tier, and the model.

## AI Toolkit

Run these searches. `internet_traffic.csv` is a sample lookup that ships with the AI Toolkit.

```text
| inputlookup internet_traffic.csv | head 2000 | apply CDTSM bits_transferred forecast_k=128
```

```text
| inputlookup internet_traffic.csv | head 5000 | apply CDTSM bits_transferred mode=anomaly method=iqr_residual
```

Forecast values, or anomaly annotations, in the results mean the search head reaches the AI Toolkit endpoint and the model answers.

Then run a search with the `ai` command, using the AI tier LLM connection you created. For the arguments, see [About the ai command](https://help.splunk.com/en/?resourceId=MLApp_User_Aboutaicommand).

## If something doesn't work

| What you see | Go to |
|---|---|
| Errors such as 401, 403, or "issuer not allowed" | [Splunk connection problems](../troubleshoot/splunk-connection.md) |
| No answer, or a timeout | [Check the platform](../install/verify.md) again, then [Troubleshoot](../troubleshoot/index.md) |

## Next steps

- Before analysts rely on it, review [Security](../operate/security.md) and set up [backups](../operate/backup-restore.md).
- Bookmark [Known issues](../troubleshoot/known-issues.md) and the [Compatibility matrix](../reference/compatibility.md), and check them before you upgrade Splunk Enterprise or the apps.
