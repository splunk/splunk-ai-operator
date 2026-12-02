#!/usr/bin/env bash
# Applies the fixture's AI Tier settings to the existing fullfeature AIPlatform. Idempotent.
# It changes only the agentruntime feature networkPolicy and splunkConfiguration.caCertRef;
# Ray, the hosted models, SAIA, Splunk and PostgreSQL are left as they are.
source "$(dirname "$0")/../lib.sh"
P="$FF_PLATFORM"

# 1. SLIM issuer trust: the in-cluster Splunk CA bundle as Secret splunk-issuer-ca (key ca.crt).
#    An explicitly profiled SLIM route requires it; the upgrade preflight refuses a platform without it (MPR-283).
if ! K get secret splunk-issuer-ca -n "$AI_NS" >/dev/null 2>&1; then
  pod=$(K get pod -n "$AI_NS" -l app.kubernetes.io/instance=splunk-splunk-standalone-standalone -o jsonpath='{.items[0].metadata.name}')
  [[ -n $pod ]] || die "in-cluster Splunk pod not found in $AI_NS"
  tmp=$(mktemp); trap 'rm -f "$tmp"' EXIT
  K exec -n "$AI_NS" "$pod" -- cat /opt/splunk/etc/auth/cacert.pem > "$tmp"
  grep -q 'BEGIN CERTIFICATE' "$tmp" || die "Splunk cacert.pem is not a PEM bundle"
  K create secret generic splunk-issuer-ca -n "$AI_NS" --from-file=ca.crt="$tmp" >/dev/null
  K label secret splunk-issuer-ca -n "$AI_NS" mpr196-fixture=true >/dev/null
  log "Secret $AI_NS/splunk-issuer-ca created from the Splunk CA bundle"
fi

# 2. AgentRuntime feature: MPR-205 networkPolicy. The operator renders AGENT_LOADERS itself (MPR-282).
idx=$(K get aiplatform "$P" -n "$AI_NS" -o json | jq '[.spec.features[].name] | index("agentruntime")')
[[ $idx != null ]] || die "AIPlatform $P has no agentruntime feature"
patch=$(jq -n --argjson i "$idx" --arg ns "$AI_NS" '[
  {op: "test", path: "/spec/features/\($i)/name", value: "agentruntime"},
  {op: "add", path: "/spec/features/\($i)/networkPolicy", value: {
     dns: {namespace: "kube-system", podSelector: {"k8s-app": "kube-dns"}},
     postgresql: {peer: {namespace: $ns, podSelector: {app: "fullfeature-postgres"}}, port: 5432},
     metrics: {namespace: "monitoring", podSelector: {"app.kubernetes.io/name": "prometheus"}},
     managedRay: true,
     runtimeEgress: [{peer: {namespace: $ns, podSelector: {"app.kubernetes.io/instance": "splunk-splunk-standalone-standalone"}}, port: 8089}]}},
  {op: "add", path: "/spec/splunkConfiguration/caCertRef", value: {name: "splunk-issuer-ca"}}]')
K patch aiplatform "$P" -n "$AI_NS" --type=json -p "$patch" >/dev/null
log "AIPlatform $P agentruntime networkPolicy and caCertRef applied"

K wait aiplatform/"$P" -n "$AI_NS" --for=condition=Ready --timeout=900s >/dev/null \
  || die "AIPlatform $P not Ready: $(K get aiplatform "$P" -n "$AI_NS" -o json | jq -c '[.status.conditions[]? | select(.status!="True") | {type, message}]')"
log "AIPlatform $P Ready"
# Platform Ready does not wait for SLIM to serve; AgentRouteAvailable is the route's readiness signal.
K wait aiservice/"$P-slim" -n "$AI_NS" --for=condition=AgentRouteAvailable --timeout=600s >/dev/null \
  || die "SLIM route not available: $(K get aiservice "$P-slim" -n "$AI_NS" -o json | jq -c '[.status.conditions[]? | select(.status!="True") | {type, message}]')"
log "SLIM AgentRouteAvailable"
