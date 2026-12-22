#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "$0")"
if [[ $# != 2 ]] || [[ "$1" != openshift-gateway.yaml && "$1" != network-policy.yaml && "$1" != traefik-dynamic.yaml ]]; then
  printf 'Usage: bash render.sh <template.yaml> <site.env>\n' >&2
  exit 2
fi
template=$1
site=$2
[[ -r "$site" ]] || { printf 'Cannot read site file\n' >&2; exit 1; }
command -v envsubst >/dev/null || { printf 'Install GNU gettext (envsubst) first\n' >&2; exit 1; }

# Treat the site file as data. Do not source or execute it.
allowed=' AI_NAMESPACE TRAEFIK_IMAGE_BY_DIGEST SAIA_PUBLIC_HOST SLIM_PUBLIC_HOST OIDC_PUBLIC_HOST MODEL_PUBLIC_HOST SPLUNK_WEB_ORIGIN SAIA_INTERNAL_ROUTE_HOST SLIM_INTERNAL_ROUTE_HOST INTERNAL_ROUTER_HOST CALLBACK_HOST INTROSPECTION_HOST SPLUNK_UPSTREAM_HOST MODEL_UPSTREAM_HOST MODEL_UPSTREAM_PORT OIDC_UPSTREAM_HOST OIDC_UPSTREAM_PORT OIDC_REALM SAIA_APP_LABEL SLIM_APP_LABEL MODEL_PROXY_NAMESPACE MODEL_PROXY_LABEL_KEY MODEL_PROXY_LABEL_VALUE '
loaded=' '
while IFS= read -r setting || [[ -n "$setting" ]]; do
  [[ -z "$setting" || "$setting" == \#* ]] && continue
  [[ "$setting" =~ ^([A-Z_]+)=(.+)$ ]] || { printf 'Invalid site setting format\n' >&2; exit 1; }
  key=${BASH_REMATCH[1]}
  val=${BASH_REMATCH[2]}
  [[ "$allowed" == *" $key "* && "$loaded" != *" $key "* ]] || { printf 'Unexpected or repeated setting: %s\n' "$key" >&2; exit 1; }
  case "$key" in
    TRAEFIK_IMAGE_BY_DIGEST) pattern='^[a-z0-9][a-z0-9._:/-]*@sha256:[a-f0-9]{64}$' ;;
    SPLUNK_WEB_ORIGIN) pattern='^https://[a-z0-9][a-z0-9.-]*(:[0-9]{1,5})?$' ;;
    *_PORT) pattern='^[1-9][0-9]{0,4}$' ;;
    *_HOST) pattern='^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$' ;;
    AI_NAMESPACE|MODEL_PROXY_NAMESPACE) pattern='^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$' ;;
    MODEL_PROXY_LABEL_KEY) pattern='^[a-zA-Z0-9][a-zA-Z0-9_.\/-]*[a-zA-Z0-9]$' ;;
    OIDC_REALM) pattern='^[a-zA-Z0-9][a-zA-Z0-9_.-]*$' ;;
    *) pattern='^[a-zA-Z0-9]([a-zA-Z0-9_.-]*[a-zA-Z0-9])?$' ;;
  esac
  [[ "$val" =~ $pattern ]] || { printf 'Invalid or placeholder value for %s\n' "$key" >&2; exit 1; }
  if [[ "$key" == *_PORT ]]; then
    (( val <= 65535 )) || { printf 'Port out of range: %s\n' "$key" >&2; exit 1; }
  fi
  export "$key=$val"
  loaded+="$key "
done < "$site"

export_spec=
for key in $allowed; do
  [[ "$loaded" == *" $key "* ]] || { printf 'Missing site value: %s\n' "$key" >&2; exit 1; }
  export_spec+="\${$key} "
done
for upstream in "$SPLUNK_UPSTREAM_HOST" "$MODEL_UPSTREAM_HOST" "$OIDC_UPSTREAM_HOST"; do
  for listener in "$SAIA_PUBLIC_HOST" "$SLIM_PUBLIC_HOST" "$OIDC_PUBLIC_HOST" "$MODEL_PUBLIC_HOST" "$CALLBACK_HOST" "$INTROSPECTION_HOST"; do
    [[ "$upstream" != "$listener" ]] || { printf 'An upstream is also a gateway hostname: %s\n' "$upstream" >&2; exit 1; }
  done
done
[[ "$CALLBACK_HOST" == "ai-tier-traefik-callback.$AI_NAMESPACE.svc."* &&
   "$INTROSPECTION_HOST" == "ai-tier-traefik-introspection.$AI_NAMESPACE.svc."* ]] ||
  { printf 'Private hostnames must match the two private ClusterIP Services\n' >&2; exit 1; }
for host in "$SAIA_PUBLIC_HOST" "$SLIM_PUBLIC_HOST" "$OIDC_PUBLIC_HOST" "$MODEL_PUBLIC_HOST"; do
  [[ "$host" != "$SAIA_INTERNAL_ROUTE_HOST" && "$host" != "$SLIM_INTERNAL_ROUTE_HOST" ]] ||
    { printf 'Use distinct gateway names, not existing HTTP Route names\n' >&2; exit 1; }
done
[[ $(printf '%s\n' "$SAIA_PUBLIC_HOST" "$SLIM_PUBLIC_HOST" "$OIDC_PUBLIC_HOST" "$MODEL_PUBLIC_HOST" | sort -u | wc -l) -eq 4 ]] ||
  { printf 'The four ingress hostnames must be distinct\n' >&2; exit 1; }

sed -E 's/__([A-Z_]+)__/\${\1}/g' "$template" | envsubst "$export_spec"
