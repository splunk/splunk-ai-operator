# AI POD data handling on OpenShift

The AI POD runs in your OpenShift cluster. Splunk AI Assistant and Splunk AI
Toolkit send requests to it for inference and retrieval. Features and
destination settings determine which data paths are active. Review this
guide with the installed app versions and your effective configuration.

## Data used for product features

| Data | Why it is used | Where it is processed or stored |
| --- | --- | --- |
| Prompts, replies, conversation titles, and tool results, including Splunk search results | Generate answers, show previous messages, and resume a chat with its context | SAIA and the selected model. SAIA v2 can store chats in the customer object store. The Assistant app can also maintain a copy in Splunk. |
| Conversation and response identifiers, ownership metadata, and agent checkpoints | Select the right user's chat, associate responses with a chat, and resume agent work | SAIA and its configured stores. The standard configuration can keep checkpoints in pod memory. User-derived identifiers and embeddings can still relate to a person. |
| SPL search history, user and role attributes, and derived descriptions | Retrieve relevant past searches for the user when personalization is configured | SAIA and the Weaviate search-history collection. Confirm which producers are enabled in the Assistant app. |
| Saved search and report details such as title, owner and SPL, plus macro, lookup and field summaries | Ground Assistant responses in the search context available in Splunk | SAIA, Weaviate, and the customer object store for supported field summaries. |
| Queued uploads, retry state and failed-task records | Process uploads asynchronously and track work that needs to be retried or investigated | SAIA workers and the customer object store. Failed-task records can include the submitted payload. |
| Toolkit inference inputs, model selection and results, including numeric series and forecasts | Run the requested model and return the results for use in Splunk searches | SLIM, the selected model workload and the Splunk app. Check app search jobs, scheduled caches and any configured request diagnostics separately. |
| Authentication tokens, signing-key references and storage or HEC credentials | Authorize requests, validate identities, and access configured services | Only the components configured to use those services. Manage credential access and rotation through the corresponding service and cluster controls. |
| Model weights and staging metadata | Install, select and load the models used for inference | The configured model store and runtime caches. |
| Resource status, request timing, outcome and source address | Check deployment health, investigate failures and monitor access | Operator and workload logs, Kubernetes Events and your configured logging platform. The Assistant proxy access format records the HTTP method and omits the request target. Other log streams and support artifacts have separate content and retention. |
| Prometheus metrics, Splunk audit events and app usage events | Monitor workload health and provide audit or usage information | Configured OpenTelemetry collectors can send metrics to customer Splunk HEC. Splunk audit and usage copies follow the corresponding app and Splunk index settings. |

## Context, retention and deletion

Review Context and scheduled uploads in the Assistant app. Turning Context
off does not by itself remove records that were previously uploaded to the
vector or object store. Review existing copies before assuming they have
expired. Chat deletion and Splunk index retention are separate controls.
Audit and usage records can remain after a chat is deleted.

Check effective lifetimes for the conversation store, vector collections,
failed uploads, diagnostic records and backups with the owners of those
stores. Include object versions, retained volume claims, and restored
copies in the review. Removing workloads does not establish that stored
data has been erased. Review the [OpenShift uninstall guidance](./openshift-readme.md#uninstall)
before removing an installation.

## Outbound connections

- **Default vendor reporting.** The AI POD operator sets opt-outs for Ray,
  vLLM and Weaviate. Review effective settings after upgrades or overrides.
- **Splunk Products Telemetry.** Review the installed Splunk app's usage-data
  settings and notice. App telemetry and optional feedback use separate
  controls from vendor reporting and from OpenTelemetry metrics sent to
  customer Splunk HEC.
- **Bring Your Own LLM.** Splunk Enterprise reaches the configured OIDC token
  endpoint. SAIA v2 sends inference requests to the configured model
  endpoint when the feature is enabled. Those requests can contain prompts,
  conversation context, or Splunk search results needed to answer the
  request. Review the selected provider's processing location, access and
  retention before enabling the connection.
- **Installation and support.** Standard installs can reach configured
  registries, chart repositories and model sources. See the
  [OpenShift network requirements](./openshift-readme.md#network-requirements).
  The installer's `diagnose` command writes a local support archive for
  troubleshooting. With cluster access it can include resource details, events,
  and current and previous pod logs across namespaces. It also includes
  installer logs, tool versions and a configuration copy with selected
  credentials redacted. Logs and resource details can still contain customer
  data. Review the archive before sharing it.
