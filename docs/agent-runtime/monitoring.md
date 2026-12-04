# AgentRuntime monitoring

AgentRuntime uses a namespaced ServiceMonitor, like SAIA and SLIM. It selects the
runtime's internal Service and scrapes its named `metrics` port over HTTP.
The generated AIService uses port 9090 and `/metrics`. The Prometheus instance
must select the ServiceMonitor's namespace and match its object selector. Its
scraper pods must match the approved AgentRuntime network policy peer.
Disabling scraping removes the operator-owned monitor, including during schema
setup. The operator's existing metrics endpoint continues to report lifecycle
state independently of the runtime scrape.

| Operator metric | Meaning |
| --- | --- |
| `splunk_ai_agentruntime_schema_status` | One sample with value 1 for the current `status`. Values are `succeeded`, `failed`, `timed_out`, `pending`, `blocked`, `not_ready`, and `unknown`. `not_ready` includes failures before a schema Job reaches a terminal state. |
| `splunk_ai_agentruntime_ready` | 1 for Ready and 0 for a current Not Ready condition. |
| `splunk_ai_agentruntime_endpoint_ready` | 1 when a usable application endpoint is observed and 0 when the Service has none. A blocked or unavailable observation produces no sample. |
| `splunk_ai_agentruntime_desired_replicas` | The current Deployment replica target, including changes by the HPA. |
| `splunk_ai_agentruntime_available_replicas` | The available replica count for the same Deployment. |

Every sample carries `ai_namespace`, `ai_service`, and `profile`. The first two
labels identify the AIService without colliding with Prometheus' scrape-target
labels. Managed services use the owning platform's canonical profile. Standalone
services use `standalone`, and an unresolved owning platform uses `unknown`.
Readiness samples require a current observation, and replica samples require an
owned Deployment whose controller has observed its latest generation. The
collector emits no samples for deleted services.
