# OpenShift: set up Traefik after the AI Tier 1.0.1 install

Use this example after `openshift_with_stack.sh install` has completed. It uses
the [OpenShift reference gateway](../fips-traefik-customer-setup.md) for SAIA and
SLIM. It adds a TLS-protected private Splunk callback and three BYOLLM routes.
The BYOLLM routes and private HTTPS listener are customer-managed additions, not
resources that the installer creates.

This example assumes an **existing Splunk Enterprise search head**, a
**Keycloak-compatible OIDC provider** with its realm at the URL root, and an
**authenticated OpenAI-compatible model API** at `/v1/chat/completions`. The
model API must already validate provider tokens. This example routes requests;
it does not install Keycloak or the model server, and Traefik does not validate
model bearer tokens. Adapt the upstream API paths for a different provider.

This is a file-provider example, not a replacement for an existing Traefik
deployment. Run it in an approved change window. If a gateway already serves
these hostnames, merge the routing rules into that gateway's supported
configuration. Do not create duplicate Routes or replace its certificates.

## 1. Get the existing Route and Service names

From the installer directory, use the config that you used for the install:

```bash
CONFIG_FILE=/absolute/path/my-openshift-cluster-config.yaml ./openshift_with_stack.sh verify-pods

oc -n ai-platform get route saia slim \
  -o 'custom-columns=NAME:.metadata.name,HOST:.spec.host,SERVICE:.spec.to.name'
oc -n openshift-ingress get services
oc -n ai-platform get pods -L app,component
oc -n provider get pods --show-labels
oc get namespace -l 'policy-group.network.openshift.io/ingress'
```

Replace the example namespace names. Use the existing internal router Service
that serves the `saia` and `slim` Routes. Confirm those Routes use private HTTP
and have ready endpoints. The ingress namespace selector in the network policy
uses the [OpenShift ingress policy group](https://docs.redhat.com/en/documentation/openshift_container_platform/4.21/html/network_security/network-policy).
If you use a different ingress topology, verify the actual router source and
adjust only that rule. Do not remove the private listener restrictions.
Confirm that Traefik can reach Splunk management TCP 8089 and both HTTPS
provider upstreams. If your cluster denies egress by default, permit only
those backends, DNS, and the internal router Service for the gateway pods.

## 2. Set the site values and obtain certificates

Work from this directory in Bash. You need `oc`, `curl`, `openssl`, and GNU
gettext (`envsubst`). Use a customer-approved Traefik 3 image by digest. Mirror
it into the approved registry for a sealed installation.
If the registry requires authentication, use your standard pull secret for
this namespace. Verify that the image runs with the OpenShift-assigned UID.

```bash
cp site.env.example site.env
${EDITOR:-vi} site.env
```

- Use distinct hostnames for the four new HTTPS Routes. Configure DNS to point
  them to the OpenShift ingress address. These names need not be exposed to the
  public internet. Keep the existing SAIA and SLIM HTTP Route hostnames as
  backend names.
- Set `SPLUNK_WEB_ORIGIN` to the exact HTTPS scheme, hostname, and optional
  port of Splunk Web, without a path or trailing slash. SAIA provides its own
  browser preflight handling. Keep SAIA's application CORS settings and review
  them for your site. The template applies a separate exact-origin CORS policy
  to SLIM.
- Use the backend hostname in each upstream certificate's SAN. The model,
  OIDC, and Splunk upstreams must not resolve back to a gateway listener.
- Verify that the name, issuer, and validity dates of every certificate are
  correct. Verify the key strength and signature algorithm against your PKI
  policy. Use a SAN for each name. Do not use the lab's certificates or private
  keys. Make sure OpenShift nodes, Splunk, and the identity provider use an
  approved and synchronized time source.

Use your PKI to supply the following files. The two serving certificate files
contain the serving certificate followed by the required intermediates. Store
both private keys outside source control and restrict file access.

| File | Purpose |
|---|---|
| `gateway-fullchain.pem`, `gateway.key` | Traefik serving cert and key. SANs cover the four new Route hostnames. |
| `private-fullchain.pem`, `private.key` | Traefik private cert and key. SANs cover `CALLBACK_HOST` and `INTROSPECTION_HOST`. |
| `splunk-ca.pem`, `model-ca.pem`, `oidc-ca.pem` | CA bundles Traefik uses to verify each fixed HTTPS upstream. |
| `gateway-ca.pem`, `private-ca.pem` | CA bundles for tests and callers of the gateway and private listeners. |

Check that both serving certificates have the required names and validity
dates. Set `PKI_DIR` to your certificate directory before you run this check:

```bash
PKI_DIR=/secure/path/ai-tier-pki
for cert in gateway-fullchain.pem private-fullchain.pem; do
  openssl x509 -in "$PKI_DIR/$cert" -noout -issuer -dates -ext subjectAltName
done
```

Make sure the browser and the **actual Splunk Python/search process** trust the
gateway CA. Make sure the SAIA and SLIM runtimes trust the private listener CA,
and that the SAIA runtime trusts the BYOLLM model-route CA. The model proxy must
trust the introspection-listener CA. Use your managed trust mechanism for the
installed builds; preserve existing trust roots. Creating a ConfigMap for
Traefik does not add that CA to any of these other trust stores. Use a supported
trust configuration for your release, not manual edits to reconciled pod
templates. For the private certificate, prefer a CA that the deployed SAIA,
SLIM, and model-proxy runtimes already trust. If the builds do not support the
necessary CA trust, stop before changing the issuer or the model endpoint.

## 3. Render and deploy the gateway

Point these shell variables at the PKI files. Nothing in `site.env` is executed
by the renderer.

```bash
set -e -o pipefail
AI_NAMESPACE=ai-platform        # Match AI_NAMESPACE in site.env.
PKI_DIR=/secure/path/ai-tier-pki
umask 077
rendered=$(mktemp -d)

for file in openshift-gateway.yaml network-policy.yaml traefik-dynamic.yaml; do
  bash render.sh "$file" site.env > "$rendered/$file"
done

oc -n "$AI_NAMESPACE" create secret tls ai-tier-traefik-public-tls \
  --cert="$PKI_DIR/gateway-fullchain.pem" --key="$PKI_DIR/gateway.key" \
  --dry-run=client -o yaml | oc apply --server-side -f -
oc -n "$AI_NAMESPACE" create secret tls ai-tier-traefik-private-tls \
  --cert="$PKI_DIR/private-fullchain.pem" --key="$PKI_DIR/private.key" \
  --dry-run=client -o yaml | oc apply --server-side -f -

oc -n "$AI_NAMESPACE" create configmap ai-tier-traefik-upstream-cas \
  --from-file=splunk-ca.pem="$PKI_DIR/splunk-ca.pem" \
  --from-file=model-ca.pem="$PKI_DIR/model-ca.pem" \
  --from-file=oidc-ca.pem="$PKI_DIR/oidc-ca.pem" \
  --dry-run=client -o yaml | oc apply --server-side -f -
oc -n "$AI_NAMESPACE" create configmap ai-tier-traefik-dynamic \
  --from-file=routes.yaml="$rendered/traefik-dynamic.yaml" \
  --dry-run=client -o yaml | oc apply --server-side -f -

# Set the restrictions before starting the gateway.
oc apply --server-side --dry-run=server -f "$rendered/network-policy.yaml"
oc apply --server-side --dry-run=server -f "$rendered/openshift-gateway.yaml"
oc apply --server-side -f "$rendered/network-policy.yaml"
oc apply --server-side -f "$rendered/openshift-gateway.yaml"
oc -n "$AI_NAMESPACE" rollout status deploy/ai-tier-traefik --timeout=180s
oc -n "$AI_NAMESPACE" get routes ai-tier-saia-https ai-tier-slim-https \
  ai-tier-oidc-https ai-tier-model-https \
  -o 'custom-columns=NAME:.metadata.name,HOST:.spec.host,ROUTER:.status.ingress[*].routerName,ADMITTED:.status.ingress[*].conditions[?(@.type=="Admitted")].status'
oc -n "$AI_NAMESPACE" get services ai-tier-traefik \
  ai-tier-traefik-callback ai-tier-traefik-introspection
```

The file provider does not need Traefik CRDs or access to the Kubernetes API.
This example uses a separate Service for each private listener. **Do not create
OpenShift Routes for the Splunk callback or introspection Service.** Check for
existing NetworkPolicies that also allow access to the gateway pods; ingress
policies are additive. Keep the identity provider admin interface and the raw
model backend off these routes. Restrict direct access to the backend Routes
and Services with your network controls. Check that the old routes work from
Traefik but cannot be used directly by application clients, before declaring the
gateway the only entry point. If both types of Route currently run on the same
router, use [OpenShift ingress sharding](https://docs.redhat.com/en/documentation/openshift_container_platform/4.21/observability/ingress_and_load_balancing/configuring-ingress-cluster-traffic)
or equivalent network controls to separate them. Do not delete the two HTTP
Routes; this gateway uses them.

| Request | Traefik listener | Upstream |
|---|---|---|
| SAIA API | Route `ai-tier-saia-https` → `websecure:8443` | Existing `saia` Route through the internal OpenShift router over HTTP |
| SLIM API | Route `ai-tier-slim-https` → `websecure:8443` | Existing `slim` Route through the internal OpenShift router over HTTP |
| Splunk keys and current context | ClusterIP `ai-tier-traefik-callback:8443` → `splunkcallback:9443` | Verified HTTPS to Splunk management `:8089` |
| BYOLLM chat completions | Route `ai-tier-model-https` → `websecure:8443` | Verified HTTPS to the authenticated model API |
| OIDC token issuance | Route `ai-tier-oidc-https` → `websecure:8443` | Verified HTTPS to the identity provider |
| OIDC token introspection | ClusterIP `ai-tier-traefik-introspection:8443` → `oidcprivate:9444` | Verified HTTPS to the identity provider |

[OpenShift passes TLS through](https://docs.redhat.com/en/documentation/openshift_container_platform/4.21/html/ingress_and_load_balancing/routes)
on all four Routes. Traefik terminates client TLS and opens separate verified
TLS connections for the Splunk, model, and identity provider upstreams. The
HTTP hop to the installed SAIA and SLIM Routes stays on the protected cluster
network, as in the OpenShift reference. Workload mTLS is not part of this example.
Check the 300-second client response limit and your OpenShift router timeouts
against real SAIA and provider response times. Raise a limit only when required.

## 4. Configure the callback and the app URLs

Keep Splunk management TLS enabled. The management server certificate and the
Splunk token-signing certificate have different roles. Follow the
[search head issuer instructions](https://splunk.github.io/splunk-ai-operator/connect/splunk-enterprise/)
for your Splunk Enterprise version and preserve existing signing material.
Where the search head uses a configurable URL issuer, set the **private
callback address** in the existing `[oauth2_settings]` stanza:

```ini
[oauth2_settings]
issuer_uri = https://ai-tier-traefik-callback.ai-platform.svc.cluster.local:8443
```

Add the same callback address to the **existing installer config**. This
fragment assumes an external search head. Do not replace any unrelated config
or delete other trusted issuers. Do not change `splunk.enabled` for an existing
bundled Splunk deployment:

```yaml
splunk:
  enabled: false
  trustedIssuers:
    - https://ai-tier-traefik-callback.ai-platform.svc.cluster.local:8443
```

Match your namespace and cluster DNS suffix. Use the supported Splunk change
process to apply the issuer setting. Add the new issuer to AI Tier first so it
can accept fresh tokens after cutover. The allowlist does not rewrite a token
or redirect a callback. Reconcile AI Tier with the same install config:

```bash
CONFIG_FILE=/absolute/path/my-openshift-cluster-config.yaml ./openshift_with_stack.sh validate
CONFIG_FILE=/absolute/path/my-openshift-cluster-config.yaml ./openshift_with_stack.sh install
oc -n ai-platform get aiplatform \
  -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.splunkConfiguration.trustedIssuers}{"\n"}{end}'
```

Apply the issuer setting on the search head. For a standalone Linux search
head, run these commands as the Splunk service owner in a maintenance window:

```bash
"$SPLUNK_HOME/bin/splunk" btool authentication list oauth2_settings |
  awk '$1 == "issuer_uri" && $2 == "=" {print $3}'
"$SPLUNK_HOME/bin/splunk" restart
```

For a managed search head or search head cluster, use its supported config
deployment and restart procedure instead. Sign out of Splunk Web and sign in
again after the change. Splunk 10.4 changed the interactive token format. Do
not assume a configured URL is the literal issuer in every token. Verify that
the deployed SAIA and SLIM images use the private callback to validate fresh
tokens. Check your versions in the published
[compatibility matrix](https://splunk.github.io/splunk-ai-operator/reference/compatibility/).
Do not use a wildcard trusted issuer. If the required lookup does not use the
address you configured, stop and use the callback configuration supported by
your release before you cut over. These rules cover the two authentication
calls only. They do not cover Agent Mode searches.
If a workflow needs another Splunk REST call, validate and add its specific
method and path on the private listener. Do not forward all of `/services/*`.

In Splunk Web:

1. Install SAIA. Install the compatible Python for Scientific Computing app
   before AI Toolkit. See [AI Toolkit app dependencies](https://help.splunk.com/en/splunk-cloud-platform/apply-machine-learning/use-ai-toolkit/6.1.0/install-and-upgrade-the-ai-toolkit/install-the-ai-toolkit).
2. In SAIA onboarding, select **AI tier** and enter
   `https://saia-https.apps.example.com`. Test a hosted-model chat.
3. In Toolkit, add a **Splunk AI tier** endpoint:
   `https://slim-https.apps.example.com/tenant/slim-api/v1alpha1`. List models
   and test an inference.

## 5. Configure BYOLLM and introspection

Configure your OIDC provider to use its canonical external issuer. In this
Keycloak example, that is `https://oidc.apps.example.com/realms/llm`. Agree on
that URL before deployment. If existing clients use a different issuer, plan
the migration with the identity team. Use the configured canonical HTTPS
hostname, and only trust proxy headers from your gateway. The example sends
both issuance and introspection to the same realm. It does not publish
discovery, browser login, or admin paths; add exact discovery/JWKS paths
separately if your clients require them. See
[Keycloak hostname settings](https://www.keycloak.org/server/hostname)
and [reverse proxy settings](https://www.keycloak.org/server/reverseproxy).

For a Keycloak version that supports these settings, add them to its managed
workload configuration. Keep its existing HTTPS listener:

```yaml
env:
  - name: KC_HOSTNAME
    value: https://oidc.apps.example.com
  - name: KC_PROXY_HEADERS
    value: xforwarded
  - name: KC_PROXY_TRUSTED_ADDRESSES
    value: "<verified-gateway-source-IP-or-CIDR>"
```

Use the source address that Keycloak sees. Limit direct access to Keycloak's
proxy listener to Traefik. Check that fresh tokens still use the canonical
issuer and the audience that the model proxy expects. Do not log tokens.

- In the **model proxy**, set its introspection endpoint to
  `https://ai-tier-traefik-introspection.ai-platform.svc.cluster.local:8443/realms/llm/protocol/openid-connect/token/introspect`.
  Use the provider's approved introspection client and secret store. Configure
  it to reject inactive tokens and enforce the provider's audience and scope
  policy. The sample NetworkPolicy assumes that this proxy runs inside the
  cluster. An external proxy needs a separately approved private connection
  and equivalent network restrictions; do not make this Service public.
- In Toolkit, create **LLM → Custom provider**, select **OIDC**, and enter:

  | Field | Example |
  |---|---|
  | Endpoint | `https://model.apps.example.com/v1` |
  | Token URL | `https://oidc.apps.example.com/realms/llm/protocol/openid-connect/token` |
  | Model | Your provider's model name |
  | Client ID, secret, and scope | Values from your approved client-credentials configuration |
  | Request timeout | A value based on measured provider latency, within gateway and router limits |

  The example allows `POST /v1/chat/completions`. If your client also requires
  model discovery, add only the authenticated `GET /v1/models` path after you
  confirm the provider supports it. Do not open all of `/v1/`.

- Test the connection and share it with **Splunk AI Assistant**. In SAIA,
  select it under **Settings → General → Model Runtime**. Use the
  [BYOLLM setup guide](https://splunk.github.io/splunk-ai-operator/connect/byo-llm/).
  If the connection picker returns HTTP 403, confirm the app version and
  documented permissions with the Splunk administrator. Do not give all users
  extra privileges or copy a lab service-role override into a customer system.

## 6. Verify and cut over

Run the two health checks from the browser/search-head network. Use the
customer's CA file or an already trusted system CA; do not use `curl -k`.

```bash
curl --fail --show-error --silent --max-time 15 --cacert "$PKI_DIR/gateway-ca.pem" \
  https://saia-https.apps.example.com/health
curl --fail --show-error --silent --max-time 15 --cacert "$PKI_DIR/gateway-ca.pem" \
  https://slim-https.apps.example.com/health

curl --silent --show-error --max-time 15 --cacert "$PKI_DIR/gateway-ca.pem" \
  --dump-header - --output /dev/null --request OPTIONS \
  --header 'Origin: https://splunk.example.com' \
  --header 'Access-Control-Request-Method: GET' \
  --header 'Access-Control-Request-Headers: authorization,content-type,request_id' \
  https://slim-https.apps.example.com/tenant/slim-api/v1alpha1/chat/models
# Expect HTTP 200 and Access-Control-Allow-Origin: https://splunk.example.com.

curl --silent --show-error --max-time 15 --cacert "$PKI_DIR/gateway-ca.pem" \
  --output /dev/null --write-out '%{http_code}\n' \
  --data 'grant_type=client_credentials' \
  https://oidc.apps.example.com/realms/llm/protocol/openid-connect/token
# Expect an OIDC client error, not a gateway 404. This sends no credentials.

curl --silent --show-error --max-time 15 --cacert "$PKI_DIR/gateway-ca.pem" \
  --output /dev/null --write-out '%{http_code}\n' \
  --data 'token=invalid-test-token' \
  https://oidc.apps.example.com/realms/llm/protocol/openid-connect/token/introspect
# Expect 404. This path is not available on the client-facing listener.

curl --silent --show-error --max-time 15 --cacert "$PKI_DIR/gateway-ca.pem" \
  --output /dev/null --write-out '%{http_code}\n' \
  --header 'Content-Type: application/json' \
  --data '{"model":"customer-model","messages":[{"role":"user","content":"Health check"}]}' \
  https://model.apps.example.com/v1/chat/completions
# Expect 401 or 403 from the model proxy without a token.

oc -n "$AI_NAMESPACE" logs -l app.kubernetes.io/name=ai-tier-traefik \
  -c traefik --since=10m --prefix --tail=120
```

From an allowed SAIA or SLIM source, check the callback over verified HTTPS:

```bash
# Run where the private Service is resolvable and reachable.
CALLBACK='https://ai-tier-traefik-callback.ai-platform.svc.cluster.local:8443'
curl --silent --show-error --max-time 15 --cacert "$PKI_DIR/private-ca.pem" \
  --output /dev/null --write-out '%{http_code}\n' \
  "$CALLBACK/services/authorization/tokens-keys?output_mode=json"  # 200
curl --silent --show-error --max-time 15 --cacert "$PKI_DIR/private-ca.pem" \
  --output /dev/null --write-out '%{http_code}\n' \
  "$CALLBACK/services/authentication/current-context"              # 401 without a token
```

1. Start a fresh Splunk Web session. Confirm SAIA history loads and chat returns
   a complete reply. Confirm the authorized `current-context` call returns 200
   in the gateway logs.
2. Run a real Toolkit search with the custom connection:

   ```spl
   | makeresults
   | ai prompt="Reply with only BYOLLM_OK" connection="customer-llm"
   | table ai_result_1
   ```

3. Run a separate SAIA browser chat after you select that connection. Verify
   the reply and confirm that the intended provider received the request. If
   Agent Mode is on, use a provider model that supports tool calls.
   Check the `oidc-token@file`, `oidc-introspection@file`, and
   `byollm-inference@file` routers. A health check or HTTP 200 on a chat
   stream alone does not verify a completed response.
4. From an unapproved workload, confirm neither private ClusterIP Service is
   reachable. If Agent Mode search is in scope, add its required private
   REST paths, approve a safe test search, and confirm it returns actual
   Splunk rows. Then restrict access to the old endpoints.
5. For certificate or CA rotation, update the Secret or ConfigMap and perform
   a controlled Traefik rollout. Recheck upstream trust, browser access, and
   both private listeners. Keep access logs free of credentials and token bodies.

   ```bash
   oc -n "$AI_NAMESPACE" rollout restart deploy/ai-tier-traefik
   oc -n "$AI_NAMESPACE" rollout status deploy/ai-tier-traefik --timeout=180s
   ```

These checks verify application traffic only. They do not establish FIPS
compliance or route control-plane, object-store, or all pod-to-pod traffic
through Traefik. See the [AI Tier security guide](https://splunk.github.io/splunk-ai-operator/operate/security/).

See the [security review](security-review.md) before you expose the gateway.
