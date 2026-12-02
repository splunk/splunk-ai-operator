#!/usr/bin/env bash
# Fixture health check. Usage: check.sh fullfeature|cpuonly [--agent] [--out DIR]
# Prints one PASS/FAIL line per check and exits nonzero, naming each failed dependency as a
# FIXTURE BLOCKER. --agent also runs the full AgentRuntime -> loader -> LLM -> Splunk MCP run(s)
# and writes the request/response captures (MCP token masked) to DIR (default: current directory).
# Credentials go from Secrets to the runtime pod's stdin and are never printed.
source "$(dirname "$0")/lib.sh"
set +e
profile="${1:-}"; shift || true
agent=false; out=.
while [[ $# -gt 0 ]]; do case $1 in --agent) agent=true;; --out) out=$2; shift;; *) die "unknown option $1";; esac; shift; done
case $profile in
  fullfeature) NS=$AI_NS; PLAT=$FF_PLATFORM; want_profile=fullfeature ;;
  cpuonly)     NS=$CPU_NS; PLAT=$CPU_PLATFORM; want_profile=cpuOnly ;;
  *) die "usage: check.sh fullfeature|cpuonly [--agent] [--out DIR]" ;;
esac
SVC=$PLAT-agentruntime-mltk
blockers=()
pass() { printf 'PASS  %s\n' "$*"; }
fail() { printf 'FAIL  %s\n' "$*"; blockers+=("$*"); }
check() { local d=$1; shift; if "$@" >/dev/null 2>&1; then pass "$d"; else fail "$d"; fi; }

echo "== MPR-196 fixture check: profile=$profile namespace=$NS $(date -u +%FT%TZ)"
# 1. Platform and services
pj=$(K get aiplatform "$PLAT" -n "$NS" -o json 2>/dev/null) || { fail "AIPlatform $NS/$PLAT exists"; pj='{}'; }
check "AIPlatform $PLAT Ready" jq -e '.status.conditions[]? | select(.type=="Ready" and .status=="True")' <<<"$pj"
check "AIPlatform status.profile=$want_profile" jq -e --arg p "$want_profile" '.status.profile==$p' <<<"$pj"
for c in "$SVC Ready" "$SVC AgentRuntimeNetworkPolicyReady" "$PLAT-slim Ready" "$PLAT-slim AgentRouteAvailable"; do
  set -- $c
  check "AIService $1 $2=True" bash -c "$KUBECTL get aiservice $1 -n $NS -o json | jq -e '.status.conditions[]? | select(.type==\"$2\" and .status==\"True\")'"
done
check "NetworkPolicy $SVC-network present" K get networkpolicy "$SVC-network" -n "$NS"
# Product route: AITK (in the in-cluster Splunk pod) must reach SLIM's API over the network.
# Any HTTP status counts as reachable; a bare GET is expected to be refused by SLIM's auth.
SPLUNK_POD=$(K get pod -n "$AI_NS" -l app.kubernetes.io/instance=splunk-splunk-standalone-standalone -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
slim_url="http://$PLAT-slim-slim-service.$NS.svc.cluster.local:8080/"
code=$(K exec -n "$AI_NS" "$SPLUNK_POD" -- curl -s -o /dev/null -w '%{http_code}' --max-time 8 "$slim_url" 2>/dev/null)
if [[ -n $code && $code != 000 ]]; then pass "SLIM reachable from AITK (Splunk pod): HTTP $code from $slim_url"
else fail "SLIM reachable from AITK (Splunk pod): no response from $slim_url"; fi
if [[ $profile == cpuonly ]]; then
  check "fixture default-deny NetworkPolicy present" K get networkpolicy fixture-default-deny -n "$NS"
  check "no Ray objects under cpuOnly" bash -c "[ -z \"\$($KUBECTL get rayservice,raycluster -n $NS -o name 2>/dev/null)\" ]"
  check "internal LLM deployment cpu-llm has an available replica" \
    bash -c "[ \"\$($KUBECTL get deploy cpu-llm -n $NS -o jsonpath='{.status.availableReplicas}' 2>/dev/null)\" -ge 1 ] 2>/dev/null"
  age=$(( $(date +%s) - $(date -d "$(K get secret ecr-registry-secret -n "$NS" -o jsonpath='{.metadata.managedFields[-1].time}')" +%s 2>/dev/null || echo 0) ))
  if (( age < 43200 )); then pass "ecr-registry-secret copy is $((age/60)) min old (< 12 h)"
  else printf 'WARN  ecr-registry-secret copy is older than 12 h: new pulls in %s fail until "cpuonly/setup.sh pull-secret"\n' "$NS"; fi
fi
POD=$(K get pod -n "$NS" -l component="$SVC" --field-selector=status.phase=Running -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
[[ -n $POD ]] || { fail "running AgentRuntime pod for $SVC"; printf 'FIXTURE BLOCKER: %s\n' "${blockers[@]}" >&2; exit 1; }
X() { K exec -i -n "$NS" "$POD" -c "$SVC" -- "$@"; }
# MPR-282: the operator renders AGENT_LOADERS (SLIM sends agentId agent-builder) and no longer sets AGENT_MODULE.
check "operator-rendered AGENT_LOADERS maps agent-builder, no AGENT_MODULE" bash -c "$KUBECTL get pod $POD -n $NS -o json | jq -e '[.spec.containers[0].env[] | {(.name): .value}] | add | (.AGENT_LOADERS | fromjson | has(\"agent-builder\")) and (has(\"AGENT_MODULE\") | not)'"

# 2. Air gap from the AgentRuntime pod
for u in https://pypi.org/simple/ https://huggingface.co http://1.1.1.1; do
  # Blocked only on a transport failure. An HTTP response of any status, error statuses included,
  # proves the destination is reachable.
  check "public egress blocked from AgentRuntime: $u" X python3 -c "
import sys,urllib.request,urllib.error
try: urllib.request.urlopen('$u',timeout=6); sys.exit(1)
except urllib.error.HTTPError: sys.exit(1)
except Exception: sys.exit(0)"
done

# 3. LLM endpoints (direct inference from the runtime pod)
X sh -c 'cat > /tmp/mpr196_llm_probe.py' < "$FIXTURE_DIR/probes/llm_probe.py"
llm_runs=("hosted $HOSTED_LLM_BASE $HOSTED_LLM_MODEL low")
[[ $profile == cpuonly ]] && llm_runs=("internal $INTERNAL_LLM_BASE $MODEL_ALIAS" "${llm_runs[@]}")
for r in "${llm_runs[@]}"; do
  set -- $r
  if line=$(X python3 /tmp/mpr196_llm_probe.py "$1 LLM" "$2" "$3" ${4:-}); then pass "${line#  }"; else fail "${line#  } ($2)"; fi
done

# 4. Splunk MCP (direct, from the runtime pod)
if K get secret "$MCP_SECRET" -n "$AI_NS" >/dev/null 2>&1 && K get secret "$MCP_NOMCP_SECRET" -n "$AI_NS" >/dev/null 2>&1; then
  X sh -c 'cat > /tmp/mpr196_mcp_probe.py' < "$FIXTURE_DIR/probes/mcp_probe.py"
  m=$({ secret_value "$AI_NS" "$MCP_SECRET" url; echo; secret_value "$AI_NS" "$MCP_SECRET" token; echo;
        secret_value "$AI_NS" "$MCP_NOMCP_SECRET" token; echo; } | X python3 /tmp/mpr196_mcp_probe.py 2>&1)
  expect() { if grep -qE "$2" <<<"$m"; then pass "Splunk MCP: $1"; else fail "Splunk MCP: $1"; fi; }
  expect "no token rejected (401)"                 '^tools/list, no token: HTTP 401'
  expect "invalid token rejected (401)"            '^tools/list, invalid token: HTTP 401'
  expect "user without mcp_tool_execute rejected (403)" 'without mcp_tool_execute: HTTP 403'
  expect "initialize 200"                          '^initialize: HTTP 200'
  expect "tools/list includes $MCP_TOOL"           "^tools/list: HTTP 200 .*$MCP_TOOL=True"
  expect "$MCP_TOOL on $MCP_INDEX returns count 5" "index=$MCP_INDEX \| stats count\): HTTP 200 .*count.:.5"
  expect "write command (outputlookup) refused"    'outputlookup.*isError=True'
else
  fail "Splunk MCP Secrets $AI_NS/$MCP_SECRET and $MCP_NOMCP_SECRET present (run splunk/mcp-secrets.sh)"
fi

# 5. Full agent run(s)
if $agent; then
  mkdir -p "$out"
  X sh -c 'cat > /tmp/mpr196_agent_capture.py' < "$FIXTURE_DIR/probes/agent_capture.py"
  runs=("hosted $HOSTED_LLM_MODEL $HOSTED_LLM_BASE 2000 low")
  [[ $profile == cpuonly ]] && runs=("internal $MODEL_ALIAS $INTERNAL_LLM_BASE 1024" "${runs[@]}")
  for r in "${runs[@]}"; do
    set -- $r; f="$out/agent-run-$profile-$1.txt"
    { secret_value "$AI_NS" "$MCP_SECRET" url; echo; secret_value "$AI_NS" "$MCP_SECRET" token; echo; } \
      | X python3 /tmp/mpr196_agent_capture.py "$profile-$1" "${@:2}" > "$f" 2>&1
    v=$(grep '^=== VERDICT' "$f" | cut -c13-)
    if [[ $v == PASS* ]]; then pass "agent run $1 LLM: ${v#PASS }"; else fail "agent run $1 LLM: ${v:-no verdict, see $f}"; fi
  done
fi

# 6. No credential in logs or captures
P=$(secret_value "$AI_NS" "$MCP_SECRET" token 2>/dev/null | cut -c1-40)
hits=0
if [[ -n $P ]]; then
  for p in $(K get pod -n "$NS" -o name); do
    n=$(K logs -n "$NS" "$p" --all-containers 2>/dev/null | grep -cF "$P"); hits=$((hits + n))
  done
  $agent && hits=$((hits + $(cat "$out"/agent-run-"$profile"-*.txt 2>/dev/null | grep -cF "$P")))
  check "MCP token absent from $NS pod logs$($agent && echo ' and captures') ($hits matches)" test "$hits" -eq 0
fi
X rm -f /tmp/mpr196_llm_probe.py /tmp/mpr196_mcp_probe.py /tmp/mpr196_agent_capture.py >/dev/null 2>&1

echo "== ${#blockers[@]} failed"
if (( ${#blockers[@]} )); then printf 'FIXTURE BLOCKER: %s\n' "${blockers[@]}" >&2; exit 1; fi
echo "FIXTURE HEALTHY: $profile"
