package common

// VectorDBClientLabel marks the pods that may connect to the AIPlatform's
// Weaviate vector database. The AIPlatform NetworkPolicy for Weaviate admits
// traffic only from pods that carry this label with value "true".
//
// Weaviate runs without authentication in the on-premises (CMP) offering, so
// any pod that can reach it has unrestricted read/write access to all vectors.
// Restricting the network path keeps that trusted access limited to the SAIA
// workloads; human access then goes through `oc port-forward` / `oc exec`,
// which the Kubernetes API server audit log records with the user identity
// (PSB SEC-CSP-LOGTRUST, CCF-18235).
const VectorDBClientLabel = "ai.splunk.com/vector-db-client"
