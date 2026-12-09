---
title: Operator API
parent: Reference
nav_order: 6
description: "The AIPlatform and AIService custom resources managed by the Splunk AI Operator."
---

# Operator API

The Splunk AI Operator manages AI tier through two Kubernetes custom resources:

- **`AIPlatform`**: the platform as a whole, including models, accelerator type, and storage. Check it with `kubectl get aiplatform -n ai-platform`.
- **`AIService`**: an individual AI service on the platform.

Field reference: [API reference](https://github.com/splunk/splunk-ai-operator/blob/main/docs/splunk-ai-operator-docs/api-reference.md).
