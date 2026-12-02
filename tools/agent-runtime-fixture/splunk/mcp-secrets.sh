#!/usr/bin/env bash
# Splunk side (external input, kept as run on fullfeature-dev): creates the least-privilege MCP test
# identity on the in-cluster Splunk and stores the connection data only in Kubernetes Secrets.
# Prerequisite: Splunk MCP Server 2.2.0 (Splunk_MCP_Server, splunk-mcp-server_220.tgz) is installed on Splunk.
# Passwords are generated here and reach the Splunk pod on stdin; tokens are read back from the pod and
# deleted there. Nothing secret is printed or written to disk outside the pod.
source "$(dirname "$0")/../lib.sh"
pod=$(K get pod -n "$AI_NS" -l app.kubernetes.io/instance=splunk-splunk-standalone-standalone -o jsonpath='{.items[0].metadata.name}')
[[ -n $pod ]] || die "in-cluster Splunk pod not found in $AI_NS"
url="https://splunk-splunk-standalone-standalone-service.$AI_NS.svc.cluster.local:8089/services/mcp"
mcp_pw=$(openssl rand -hex 18); nomcp_pw=$(openssl rand -hex 18)
K exec -i -n "$AI_NS" "$pod" -- sh -c 'cat > /tmp/mpr196-setup.sh' < "$FIXTURE_DIR/splunk/splunk-setup.sh"
printf '%s\n%s\n' "$mcp_pw" "$nomcp_pw" | K exec -i -n "$AI_NS" "$pod" -- bash /tmp/mpr196-setup.sh
K exec -n "$AI_NS" "$pod" -- rm -f /tmp/mpr196-setup.sh
read_tok() { K exec -n "$AI_NS" "$pod" -- cat "/tmp/mpr196/$1"; }
apply_secret() { K create secret generic "$1" -n "$AI_NS" "${@:2}" --dry-run=client -o json \
  | jq '.metadata.labels={"mpr196-fixture":"true"}' | K apply -f - >/dev/null; }
apply_secret mpr196-splunk-mcp-identity --from-literal=username=mpr196-mcp --from-literal=password="$mcp_pw" \
  --from-literal=nomcp-username=mpr196-nomcp --from-literal=nomcp-password="$nomcp_pw"
apply_secret "$MCP_SECRET" --from-literal=url="$url" --from-literal=username=mpr196-mcp --from-literal=token="$(read_tok mcp.token)"
apply_secret "$MCP_NOMCP_SECRET" --from-literal=username=mpr196-nomcp --from-literal=token="$(read_tok nomcp.token)"
unset mcp_pw nomcp_pw
K exec -n "$AI_NS" "$pod" -- rm -rf /tmp/mpr196
log "Secrets $MCP_SECRET, $MCP_NOMCP_SECRET and mpr196-splunk-mcp-identity written in $AI_NS; token files removed from the Splunk pod"
