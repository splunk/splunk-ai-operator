---
title: Images and bill of materials
parent: Reference
nav_order: 5
description: "Container images in each release, and where to find the full bill of materials and SBOM."
---

# Images and bill of materials

## Container images

<!-- BEGIN GENERATED: images -->

| Image (AI Tier 1.0.1) |
|---|
| `docker.io/splunk/ai-tier-saia-data-loader:v1.0.1` |
| `docker.io/splunk/ai-tier-saia-api-v2:v1.0.1` |
| `docker.io/splunk/ai-tier-saia-api:v1.0.1` |
| `docker.io/splunk/ai-tier-ray-head:v1.0.1` |
| `docker.io/splunk/ai-tier-ray-worker:v1.0.1` |
| `docker.io/splunk/splunk-ai-operator:v1.0.1` |
| `docker.io/splunk/ai-tier-slim-service:v1.0.1` |
| `docker.io/splunk/splunk:10.2-rhel9` |
| `docker.io/splunk/splunk-operator:3.0.0` |
| `docker.io/semitechnologies/weaviate:stable-v1.28-007846a` |
| `docker.io/otel/opentelemetry-collector-contrib:0.122.1` |
| `docker.io/fluent/fluent-bit:1.9.6` |
| `docker.io/library/nginx:1.27-alpine` |

<!-- END GENERATED: images -->

Air-gapped installs mirror these images. See [Mirror container images](../install/k0s-air-gapped.md#mirror-container-images).

## Bill of materials and SBOM

Each GitHub release has these assets:

- `bom-<version>.txt` and `bom-<version>.json`: every container image in the release (CycloneDX for the JSON file).
- `sbom-operator-<version>.cyclonedx.json`: software bill of materials for the operator image.
- `compatibility-matrix.yaml`: versions and dependencies.

For 1.0.0, see the [v1.0.0 release](https://github.com/splunk/splunk-ai-operator/releases/tag/v1.0.0). How to read and use the BOM: [Bill of materials](https://github.com/splunk/splunk-ai-operator/blob/main/docs/splunk-ai-operator-docs/bill-of-materials.md).

## Models

AI Tier 1.0.1 stages these models from Hugging Face, more than 120 GB in total. Review each model's license on its Hugging Face page.

| Model | Hugging Face repository |
|---|---|
| Gemma 4 31B | [google/gemma-4-31B-it](https://huggingface.co/google/gemma-4-31B-it) on L40S clusters; [google/gemma-4-31B-it-qat-w4a16-ct](https://huggingface.co/google/gemma-4-31B-it-qat-w4a16-ct) (4-bit) on H100 and RTX PRO 6000 clusters |
| GPT-OSS 20B | [openai/gpt-oss-20b](https://huggingface.co/openai/gpt-oss-20b) |
| Cisco Time Series Model | [cisco-ai/cisco-time-series-model-1.0](https://huggingface.co/cisco-ai/cisco-time-series-model-1.0) |
| all-MiniLM-L6-v2 (embeddings) | [sentence-transformers/all-MiniLM-L6-v2](https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2) |
| UAE-Large-V1 (embeddings) | [WhereIsAI/UAE-Large-V1](https://huggingface.co/WhereIsAI/UAE-Large-V1) |
| ms-marco-MiniLM-L-6-v2 (reranking) | [cross-encoder/ms-marco-MiniLM-L-6-v2](https://huggingface.co/cross-encoder/ms-marco-MiniLM-L-6-v2) |
| multilingual-e5 language detection | [Mike0307/multilingual-e5-language-detection](https://huggingface.co/Mike0307/multilingual-e5-language-detection) |
| xlm-roberta-base language detection | [papluca/xlm-roberta-base-language-detection](https://huggingface.co/papluca/xlm-roberta-base-language-detection) |
| mBART-50 translation | [facebook/mbart-large-50-many-to-many-mmt](https://huggingface.co/facebook/mbart-large-50-many-to-many-mmt) |
| Stanford de-identifier | [StanfordAIMI/stanford-deidentifier-base](https://huggingface.co/StanfordAIMI/stanford-deidentifier-base) |
