#!/usr/bin/env bash
# Removes only test-owned AI Tier state. Usage: reset.sh cpuonly | mcp-secrets
#   cpuonly      deletes the cpuOnly AIPlatform, then the test-owned namespace (fixture policies,
#                checkpoint DB and its Secret, internal LLM, copied Secrets). Nothing outside it is touched.
#   mcp-secrets  deletes the MCP connection Secrets in ai-platform (recreate with splunk/mcp-secrets.sh).
# Never touched: the fullfeature AIPlatform and its workloads, Ray and the hosted models, SAIA, the operator,
# CRDs, the fullfeature PostgreSQL data, the in-cluster Splunk and its apps, users, roles and index.
source "$(dirname "$0")/lib.sh"
case "${1:-}" in
  cpuonly)
    [[ -n $(K get ns "$CPU_NS" -o jsonpath='{.metadata.labels.mpr196-fixture}' 2>/dev/null) ]] \
      || die "namespace $CPU_NS is missing or has no mpr196-fixture label; refusing to delete it"
    K delete aiplatform "$CPU_PLATFORM" -n "$CPU_NS" --ignore-not-found --wait=true --timeout=300s >/dev/null
    log "AIPlatform $CPU_PLATFORM deleted"
    K delete namespace "$CPU_NS" --wait=true --timeout=300s >/dev/null
    log "namespace $CPU_NS deleted" ;;
  mcp-secrets)
    for s in "$MCP_SECRET" "$MCP_NOMCP_SECRET" mpr196-splunk-mcp-identity; do
      K delete secret "$s" -n "$AI_NS" --ignore-not-found >/dev/null; log "Secret $AI_NS/$s deleted"
    done ;;
  *) die "usage: reset.sh cpuonly | mcp-secrets" ;;
esac
