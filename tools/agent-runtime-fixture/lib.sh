# Shared helpers. Source from the fixture scripts; needs bash >= 4, jq and base64.
# KUBECTL overrides the client, for example KUBECTL="sudo k0s kubectl" on a k0s controller.
set -euo pipefail
FIXTURE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=/dev/null
source "$FIXTURE_DIR/pins.env"
KUBECTL="${KUBECTL:-kubectl}"
K() { $KUBECTL "$@"; }
log() { printf '%s %s\n' "$(date -u +%H:%M:%SZ)" "$*"; }
die() { printf 'FIXTURE BLOCKER: %s\n' "$*" >&2; exit 1; }
# Reads one key of a Secret without echoing it; use only in pipes to stdin.
secret_value() { K get secret "$2" -n "$1" -o jsonpath="{.data.$3}" | base64 -d; }
# Copies ai-platform's current ECR pull secret (refreshed by the cluster) into a namespace.
copy_pull_secret() {
  K get secret ecr-registry-secret -n "$AI_NS" -o json \
    | jq --arg ns "$1" '{apiVersion, kind, type, data, metadata: {name: .metadata.name, namespace: $ns, labels: {"mpr196-fixture": "true"}}}' \
    | K apply -f - >/dev/null
}
# Substitutes pinned values into a manifest template.
render() {
  sed -e "s#@LLAMA_IMAGE@#$LLAMA_IMAGE#g; s#@MODEL_IMAGE@#$MODEL_IMAGE#g; s#@MODEL_FILE@#$MODEL_FILE#g" \
      -e "s#@MODEL_ALIAS@#$MODEL_ALIAS#g; s#@LLM_NODE@#$LLM_NODE#g; s#@POSTGRES_IMAGE@#$POSTGRES_IMAGE#g" \
      -e "s#@CPU_NS@#$CPU_NS#g; s#@CPU_PLATFORM@#$CPU_PLATFORM#g; s#@AI_NS@#$AI_NS#g" "$1"
}
