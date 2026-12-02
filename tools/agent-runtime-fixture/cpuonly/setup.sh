#!/usr/bin/env bash
# Builds the cpuOnly fixture in its own test-owned namespace. Idempotent; safe to rerun.
# Steps: base (namespace, policies, Secrets, checkpoint DB) -> llm (internal CPU LLM) -> platform (cpuOnly AIPlatform).
source "$(dirname "$0")/../lib.sh"
D="$FIXTURE_DIR/cpuonly"
step="${1:-all}"
[[ $MODEL_IMAGE != *MODEL_DIGEST* ]] || die "pins.env MODEL_IMAGE has no digest"

wait_ready() { # kind/name timeout
  K rollout status "$1" -n "$CPU_NS" --timeout="$2" >/dev/null || die "$1 in $CPU_NS not ready after $2"
  log "$1 ready"
}

if [[ $step == all || $step == base ]]; then
  K get secret splunk-issuer-ca -n "$AI_NS" >/dev/null 2>&1 || die "Secret $AI_NS/splunk-issuer-ca missing: run fullfeature/setup.sh first"
  render "$D/fixture.yaml" | K apply -f - >/dev/null
  log "namespace $CPU_NS, fixture NetworkPolicies and checkpoint-db applied"
  copy_pull_secret "$CPU_NS"
  K get secret splunk-issuer-ca -n "$AI_NS" -o json \
    | jq --arg ns "$CPU_NS" '{apiVersion, kind, type, data, metadata: {name: .metadata.name, namespace: $ns, labels: {"mpr196-fixture": "true"}}}' \
    | K apply -f - >/dev/null
  log "ecr-registry-secret and splunk-issuer-ca copied from $AI_NS"
  if ! K get secret mltk-postgres-conn -n "$CPU_NS" >/dev/null 2>&1; then
    pw=$(openssl rand -hex 24); h="checkpoint-db.$CPU_NS.svc.cluster.local"
    K create secret generic mltk-postgres-conn -n "$CPU_NS" \
      --from-literal=PG_HOST="$h" --from-literal=PG_PORT=5432 --from-literal=PG_USER=agent \
      --from-literal=PG_PASSWORD="$pw" --from-literal=PG_DBNAME=agentruntime \
      --from-literal=PG_SSLMODE=disable --from-literal=PGSSLMODE=disable \
      --from-literal=DATABASE_URL="postgresql://agent:$pw@$h:5432/agentruntime?sslmode=disable" >/dev/null
    unset pw
    K label secret mltk-postgres-conn -n "$CPU_NS" mpr196-fixture=true >/dev/null
    log "checkpoint Secret mltk-postgres-conn created (generated password, not printed)"
  fi
  wait_ready deploy/checkpoint-db 180s
fi

if [[ $step == all || $step == llm ]]; then
  render "$D/llm.yaml" | K apply -f - >/dev/null
  wait_ready deploy/cpu-llm 600s
fi

if [[ $step == all || $step == platform ]]; then
  render "$D/platform.yaml" | K apply -f - >/dev/null
  log "AIPlatform $CPU_PLATFORM applied; waiting for Ready"
  K wait aiplatform/"$CPU_PLATFORM" -n "$CPU_NS" --for=condition=Ready --timeout=900s >/dev/null \
    || die "AIPlatform $CPU_PLATFORM not Ready: $(K get aiplatform "$CPU_PLATFORM" -n "$CPU_NS" -o json | jq -c '[.status.conditions[]? | select(.status!="True") | {type, message}]')"
  log "AIPlatform $CPU_PLATFORM Ready"
  # Platform Ready does not wait for SLIM to serve; AgentRouteAvailable is the route's readiness signal.
  K wait aiservice/"$CPU_PLATFORM-slim" -n "$CPU_NS" --for=condition=AgentRouteAvailable --timeout=600s >/dev/null \
    || die "SLIM route not available: $(K get aiservice "$CPU_PLATFORM-slim" -n "$CPU_NS" -o json | jq -c '[.status.conditions[]? | select(.status!="True") | {type, message}]')"
  log "SLIM AgentRouteAvailable"
fi

if [[ $step == pull-secret ]]; then
  copy_pull_secret "$CPU_NS"; log "ecr-registry-secret refreshed in $CPU_NS"
fi
