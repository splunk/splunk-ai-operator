# Set up Traefik ingress for Splunk AI POD

Use this procedure to place an in-cluster Traefik gateway in front of SAIA and
Slim and to route their Splunk token-validation callbacks. Public TLS
terminates at Traefik. Traefik forwards HTTP to the existing SAIA and Slim
OpenShift Routes. SAIA and Slim send callbacks to a private Traefik listener;
Traefik connects to the Splunk management endpoint over certificate-verified
HTTPS on port 8089.

For a private HTTPS callback and Bring Your Own LLM (BYOLLM), use the
[optional addendum](#add-a-private-https-callback-and-byollm) after steps 1 and 2.
It uses the same Traefik deployment and the same SAIA and SLIM routes.

```mermaid
flowchart LR
  C[Browser or Splunk client] -->|HTTPS; passthrough Route| O[OpenShift router]
  O -->|TLS| T[Traefik; terminates TLS]
  T -->|HTTP :80; application Route Host| OI[OpenShift internal router]
  OI -->|existing HTTP Route| S[SAIA]
  OI -->|existing HTTP Route| L[Slim]
  S -->|HTTP; private Traefik Service :8080| T
  L -->|HTTP; private Traefik Service :8080| T
  T -->|verified HTTPS :8089| X[Splunk]
```

## Before you begin

Have the following values available:

| Value | Use |
|---|---|
| SAIA public hostname | Browser URL routed to SAIA through Traefik |
| Slim public hostname | Client URL routed to Slim through Traefik |
| Existing SAIA and Slim Route hostnames | `Host` values used by the OpenShift internal router to select each application |
| OpenShift internal router HTTP Service | Traefik's HTTP upstream for the existing application Routes |
| Public TLS certificate and private key | Certificate SANs must match the public Traefik hostnames |
| Splunk management hostname and port | HTTPS callback target; use port `8089` |
| Splunk CA certificate and certificate SAN | Configure and verify the callback TLS connection |
| Splunk Web origin | Exact scheme, hostname, and port allowed by the Slim browser CORS middleware |

This procedure assumes SAIA and Slim are already deployed with HTTP OpenShift
Routes in the `ai-platform` namespace. Configure Traefik's Kubernetes CRD
provider to watch only that namespace. Use one Traefik replica, with public
HTTPS on pod port `8443` and private callback HTTP on port `8080`.

## 1. Deploy Traefik

1. Install the Traefik CRDs and deploy Traefik in `ai-platform` using the image
   approved for your environment. The reference profile used Traefik 3.6.14 on
   linux/amd64 and set `GODEBUG=fips140=only`. To log TLS connection setup
   and close events, use `docker.io/splunk/traefik:v3.6.22`. See
   [5. Log TLS connections](#5-log-tls-connections).
2. Configure separate Traefik entrypoints: public HTTPS on `:8443` and private
   callback HTTP on `:8080`.
3. Configure the Kubernetes CRD provider to watch `ai-platform` only. Disable
   cluster-scoped CRD resources and the Kubernetes Ingress provider.
4. Run the pod as non-root, with a read-only root filesystem, no added
   capabilities, and the `RuntimeDefault` seccomp profile.
5. Create two Services:
   - A public Service on port `443` targeting Traefik pod port `8443`.
   - A `ClusterIP` callback Service on port `8080` targeting Traefik pod port
     `8080`. Do not create an OpenShift Route for this callback Service.
6. Configure Traefik to use the public certificate and key for the public
   HTTPS entrypoint.

> `GODEBUG=fips140=only` selects Go's strict FIPS mode for testing and
> assessment; the setting alone does not establish FIPS qualification of the
> image or deployment. See the [Go FIPS 140-3 guidance](https://go.dev/doc/security/fips140).

## 2. Route public traffic through Traefik

1. For each public hostname, create an OpenShift Route with TLS termination
   set to `passthrough`, targeting the Traefik public Service on port `443`.
   This passes the TLS connection to Traefik, where the configured certificate
   terminates it.
2. Create one Traefik HTTPS router for the SAIA hostname and one for the Slim
   hostname.
3. Configure each router's HTTP upstream as the OpenShift internal router
   Service on port `80`:
   - Set the upstream `Host` to the existing SAIA Route hostname for the SAIA
     router.
   - Set the upstream `Host` to the existing Slim Route hostname for the Slim
     router.
   - Preserve the request path, query string, authorization headers, and
     response when forwarding.
4. Do not add a Traefik CORS middleware to the SAIA router. Use the existing
   application preflight behavior.
5. Attach a CORS middleware to the Slim router. Configure it with the exact
   Splunk Web origin, credentials enabled, the methods requested by the
   browser, and allow the headers observed in the browser preflight:
   `Authorization`, `Content-Type`, `request_id`,
   `x-request-id`, `X-Requested-With`, `Splunk-Client`, and `X-Stack-URL`.

## 3. Route Splunk callbacks through the private listener

1. Configure SAIA and Slim to send their callbacks to the private Traefik
   Service over HTTP on port `8080`. Keep this listener private; do not expose
   it with an OpenShift Route.
2. Create a Traefik router on the private callback entrypoint for only these
   GET paths:

   | Path | Expected response without a bearer token |
   |---|---|
   | `/services/authorization/tokens-keys` | HTTP 200 |
   | `/services/authentication/current-context` | HTTP 401 |

3. Configure the router's upstream as the Splunk management endpoint over
   HTTPS on port `8089`. Attach a `ServersTransport` configured with the
   Splunk CA certificate and `serverName` matching the Splunk certificate SAN.
   Keep certificate-chain and hostname verification enabled.
4. Preserve the callback path, query string, and authorization header when
   forwarding. Do not route all of `/services/*`. Add another path only after
   identifying and validating the specific callback that requires it.

The callback connection must reach Splunk from Traefik. Keep TLS encrypted to
Splunk and verify the Splunk certificate. Confirm the required route and
firewall access from Traefik in your environment; direct cluster-to-Splunk
network reachability was not established by the reference validation.

## 4. Verify the setup

1. From a client that trusts the public certificate, request `/health` through
   both public hostnames. Confirm each request returns HTTP 200 and the client
   validates the certificate chain and hostname.
2. Open the SAIA assistant in Splunk Web. Confirm the browser loads the
   conversation history and that SAIA metadata and query requests pass through
   the public Traefik router.
3. From Splunk AI Toolkit, load the Slim model list and run a non-streaming
   inference. Confirm the browser accepts the Slim CORS response and the
   inference request reaches Slim through the public router.
4. From both the SAIA and Slim workloads, request each callback path through
   the private Traefik Service without a bearer token. Confirm the responses
   match the table above.
5. Review Traefik access and error logs. Confirm each public request selected
   the intended SAIA or Slim upstream and each callback used the HTTPS
   upstream with successful CA and hostname verification.

## 5. Log TLS connections

The `docker.io/splunk/traefik:v3.6.22` image can write one log event when a
TLS connection is set up and one log event when it closes.
These events are off by default.

| Event `side` | Connections in this setup |
|---|---|
| `server` | Inbound TLS connections to the public HTTPS entrypoint `:8443` |
| `client` | Outbound TLS connections from Traefik to Splunk on port `8089` |

The private callback listener on `:8080` and the upstream to the OpenShift
internal router on port `80` use HTTP. They have no TLS events.
The optional HTTPS addendum adds `server` events on ports `9443` and `9444`.
It also adds `client` events for the model proxy on port `443` and Keycloak
on port `8443`.

By default, Traefik also checks for new Traefik releases. This check is a TLS
connection from Traefik to `https://update.traefik.io/`, and it has no TLS
events. To remove this connection, turn off the check with
`--global.checkNewVersion=false`.

### Turn on the events

1. Add these settings to the Traefik container. Keep the other arguments of
   the container.

   | Setting | Value |
   |---|---|
   | Environment variable `SPLUNK_TRAEFIK_TLS_CONNECTION_LOG` | `true` |
   | Argument `--log.level` | `INFO` or `DEBUG` |
   | Argument `--log.format` | `json` |
   | Argument `--global.checkNewVersion` | `false` |

   ```yaml
   containers:
     - name: traefik
       image: docker.io/splunk/traefik:v3.6.22
       args:
         # Keep the existing arguments.
         - --log.level=INFO
         - --log.format=json
         - --global.checkNewVersion=false
       env:
         - name: SPLUNK_TRAEFIK_TLS_CONNECTION_LOG
           value: "true"
   ```

2. Apply the change. Kubernetes replaces the Traefik pod with a pod that uses
   the new settings. Traefik writes the events to the Traefik log. This log is
   the container standard output, unless you set `--log.filePath`.

To turn the events off, remove the environment variable or set it to `false`.

### Event fields

| Field | Value |
|---|---|
| `event` | `tls.setup` or `tls.close` |
| `conn_id` | A random 128-bit connection ID, as 32 hexadecimal characters. The `tls.setup` and `tls.close` events of one connection have the same ID. |
| `side` | `server` for an inbound connection, or `client` for an outbound connection |
| `local` | The IP address and port of Traefik |
| `peer` | The IP address and port of the other end of the TCP connection |
| `service` | `traefik` (`tls.setup` only) |
| `server_name` | The TLS server name (SNI) of the connection (`tls.setup` only) |
| `peer_subject`, `peer_san`, `peer_cert_serial` | The subject, the subject alternative names, and the serial number (hexadecimal) of the peer certificate. These fields are present only when the peer sends a certificate (`tls.setup` only). |
| `peer_auth` | `verified`, `verified_by_callback`, `failed`, `not_verified`, or `no_certificate` (`tls.setup` only) |
| `result` | `success` or `failure` (`tls.setup` only) |
| `failure_reason` | The TLS error, when the setup fails |
| `reason` | `local_close`, `peer_closed`, `timeout`, `error`, or `setup_failed` (`tls.close` only) |
| `error` | The connection error, when it is known (`tls.close` only) |
| `time` | The time of the event, in RFC 3339 format |

The following example shows one inbound connection, one outbound connection to
Splunk, and one outbound connection that failed certificate verification. The
values are examples.

```json
{"level":"info","event":"tls.setup","conn_id":"9079a666e5eccbd642a11b863c67fd10","side":"server","local":"10.128.2.15:8443","peer":"10.131.0.2:51834","service":"traefik","server_name":"saia.example.com","peer_auth":"no_certificate","result":"success","time":"2026-12-04T09:52:06Z","message":"TLS connection set up"}
{"level":"info","event":"tls.close","conn_id":"9079a666e5eccbd642a11b863c67fd10","side":"server","local":"10.128.2.15:8443","peer":"10.131.0.2:51834","reason":"peer_closed","time":"2026-12-04T09:52:07Z","message":"TLS connection closed"}
{"level":"info","event":"tls.setup","conn_id":"c045b65c668b39e05a56b4d12d0f12fc","side":"client","local":"10.128.2.15:40112","peer":"192.0.2.10:8089","service":"traefik","server_name":"splunk.example.com","peer_subject":"CN=splunk.example.com","peer_san":["DNS:splunk.example.com"],"peer_cert_serial":"385DA6D8D5831FBAB14400609E7650F526844D75","peer_auth":"verified","result":"success","time":"2026-12-04T09:52:06Z","message":"TLS connection set up"}
{"level":"info","event":"tls.close","conn_id":"c045b65c668b39e05a56b4d12d0f12fc","side":"client","local":"10.128.2.15:40112","peer":"192.0.2.10:8089","reason":"local_close","time":"2026-12-04T09:53:36Z","message":"TLS connection closed"}
{"level":"info","event":"tls.setup","conn_id":"823ca4ca2d1462a52304dbd9c2f55622","side":"client","local":"10.128.2.15:40120","peer":"192.0.2.10:8089","service":"traefik","server_name":"splunk.example.com","peer_subject":"CN=splunk.example.com","peer_san":["DNS:splunk.example.com"],"peer_cert_serial":"385DA6D8D5831FBAB14400609E7650F526844D75","peer_auth":"failed","result":"failure","failure_reason":"tls: failed to verify certificate: x509: certificate signed by unknown authority","time":"2026-12-04T09:54:10Z","message":"TLS connection setup failed"}
{"level":"info","event":"tls.close","conn_id":"823ca4ca2d1462a52304dbd9c2f55622","side":"client","local":"10.128.2.15:40120","peer":"192.0.2.10:8089","reason":"setup_failed","time":"2026-12-04T09:54:10Z","message":"TLS connection closed"}
```

### Verify the events

1. Do steps 1 and 4 of [4. Verify the setup](#4-verify-the-setup).
2. Read the TLS events in the Traefik log:

   ```bash
   oc logs -n ai-platform deployment/<traefik-deployment> | grep '"event":"tls\.'
   ```

3. Confirm that there is a `tls.setup` event with `"side":"server"` for the
   public request, and a `tls.setup` event with `"side":"client"` and a `peer`
   on port `8089` for the callback.
4. Confirm that each `tls.setup` event has a `tls.close` event with the same
   `conn_id`. Traefik can keep a connection to Splunk open for more requests.
   The `tls.close` event of that connection comes when Traefik closes the idle
   connection.

## Add a private HTTPS callback and BYOLLM

Complete steps 1 and 2 first. Use this section for BYOLLM routes and, as an
option, an HTTPS callback. The BYOLLM routes do not depend on the callback. If
the HTTP callback from
[3. Route Splunk callbacks through the private listener](#3-route-splunk-callbacks-through-the-private-listener)
is in use, keep it active until the move is complete. Keep the current Traefik
deployment, Kubernetes CRD provider, and SAIA and SLIM routes. This example
adds four rules to the same gateway. It assumes you have an external Splunk
search head, an authenticated OpenAI-compatible model proxy, and a Keycloak
realm. It does not install them.

Replace the example names, ports, and labels with your site values. Confirm
that Traefik can reach all three HTTPS upstreams. Do not use gateway addresses
as upstream addresses. Preserve the existing Keycloak issuer. The example
uses `https://oidc.apps.example.com/realms/llm`. If necessary, configure the
provider's [canonical hostname and trusted proxy settings](https://www.keycloak.org/server/reverseproxy)
before you publish the token URL. Restrict direct access to the model and OIDC
upstreams. Do not route to an unauthenticated model server.

### 1. Configure CA trust and the additional rules

Items marked "step 4 only" are for the HTTPS callback. For BYOLLM only, leave
them out: the `traefik-callback` SAN, the `splunk-ca.pem` file and its
`splunk.pem` ConfigMap entry, the `splunk-callback` router, the
`splunk-management` service, the `splunk-tls` transport, the `splunk-callback`
entrypoint, the port 9443 policy rule, and the `traefik-callback` Service.
If you add the HTTPS callback later, step 4 of this addendum tells you how to
add these items.

Use PKI-issued certificates. Check the SANs, issuer, validity, key strength,
and signature algorithm with `openssl x509 -in <certificate.pem> -noout -text`.
Keep the current SAIA and SLIM certificates. Add serving certificates for the
two new client-facing names and for private introspection. Add the private
callback DNS name only for step 4. Give Traefik the CAs for the model proxy
and Keycloak. Add the Splunk management CA only for step 4. Keep private keys
in TLS Secrets and client credentials in the site's secret store.

| Caller | CA to trust |
|---|---|
| Splunk search runtime and SAIA runtime | CA for `model.apps.example.com` and `oidc.apps.example.com` |
| SAIA and SLIM Python probes (step 4 only) | CA for the private Splunk callback |
| Model proxy runtime | CA for the private introspection Service |
| Traefik | Model proxy and Keycloak upstream CAs, plus the Splunk management CA for step 4 only |

AI Tier 1.0.1 has no supported setting to add a CA to the SAIA or SLIM pods.
Use a CA that SAIA already trusts for its BYOLLM HTTPS endpoints. For step 4
only, use a private callback certificate from a CA that the deployed SAIA and
SLIM images already trust. If no CA that both images trust can issue it,
**stop before you change the issuer.** Keep the private HTTP callback from
step 3 of the main procedure. Keep certificate verification enabled for its
connection to Splunk.

In a recorded test, SLIM warned that it did not verify certificates for
outbound Splunk TLS when no Splunk CA bundle was set. Trust in the image's CA
store does not show that the SLIM application verifies the callback. Without
verification, HTTPS encrypts that connection but does not authenticate the
server. Traefik still verifies its separate HTTPS connection to Splunk.
AI Tier 1.0.1 does not set a Splunk CA bundle for SLIM. Step 4 of this
addendum tests the callback clients before you change the production issuer.

Use the supported trust configuration for your Splunk search runtime and model
proxy. Keep their existing trust roots. Browser trust does not apply to server
requests. Do not disable certificate verification or edit the SAIA or SLIM
pods to add a CA.

Use unused names for the two new private Services. If either example name is
in use, choose a different one. Use the new DNS name in the configuration,
certificate SANs, and tests. Do not replace the HTTP callback Service.

Save the following as `ai-tier-extra-routes.yaml`. Replace the example DNS
names and realm. `websecure` is the existing HTTPS entrypoint on port 8443.

```yaml
tls:
  certificates:
    - {certFile: /etc/traefik/extra-public/tls.crt, keyFile: /etc/traefik/extra-public/tls.key}
    - {certFile: /etc/traefik/extra-private/tls.crt, keyFile: /etc/traefik/extra-private/tls.key}
http:
  routers:
    splunk-callback:  # Step 4 only.
      entryPoints: [splunk-callback]
      rule: 'Host(`traefik-callback.ai-platform.svc.cluster.local`) && Method(`GET`) && (Path(`/services/authorization/tokens-keys`) || Path(`/services/authentication/current-context`))'
      service: splunk-management
      tls: {}
    byollm-inference:
      entryPoints: [websecure]
      rule: 'Host(`model.apps.example.com`) && Method(`POST`) && Path(`/v1/chat/completions`)'
      service: model
      tls: {}
    oidc-token:
      entryPoints: [websecure]
      rule: 'Host(`oidc.apps.example.com`) && Method(`POST`) && Path(`/realms/llm/protocol/openid-connect/token`)'
      middlewares: [oidc-headers]
      service: keycloak
      tls: {}
    oidc-introspection:
      entryPoints: [oidc-introspection]
      rule: 'Host(`traefik-introspection.ai-platform.svc.cluster.local`) && Method(`POST`) && Path(`/realms/llm/protocol/openid-connect/token/introspect`)'
      middlewares: [oidc-headers]
      service: keycloak
      tls: {}
  middlewares:
    oidc-headers:
      headers:
        customRequestHeaders:
          Forwarded: ''
          X-Forwarded-Host: oidc.apps.example.com
          X-Forwarded-Port: '443'
          X-Forwarded-Proto: https
          X-Forwarded-Prefix: ''
        customResponseHeaders: {Cache-Control: no-store}
  services:
    splunk-management:  # Step 4 only.
      loadBalancer:
        passHostHeader: false
        serversTransport: splunk-tls
        servers: [{url: 'https://splunk-mgmt.example.com:8089'}]
    model:
      loadBalancer:
        passHostHeader: false
        serversTransport: model-tls
        servers: [{url: 'https://model-auth.provider.svc.cluster.local:443'}]
    keycloak:
      loadBalancer:
        passHostHeader: false
        serversTransport: keycloak-tls
        servers: [{url: 'https://keycloak.provider.svc.cluster.local:8443'}]
  serversTransports:
    splunk-tls:  # Step 4 only.
      {serverName: splunk-mgmt.example.com, rootCAs: [/etc/traefik/upstream-cas/splunk.pem], insecureSkipVerify: false}
    model-tls: {serverName: model-auth.provider.svc.cluster.local, rootCAs: [/etc/traefik/upstream-cas/model.pem], insecureSkipVerify: false}
    keycloak-tls: {serverName: keycloak.provider.svc.cluster.local, rootCAs: [/etc/traefik/upstream-cas/oidc.pem], insecureSkipVerify: false}
```

Put these files in the PKI directory. The SANs in the table are on the server
certificates, not on the CA bundles or keys.

| File | Contents | Required DNS SANs on the server certificate |
|---|---|---|
| `public-fullchain.pem`, `public.key` | Public serving chain and matching private key | `model.apps.example.com`, `oidc.apps.example.com` |
| `private-fullchain.pem`, `private.key` | Private serving chain and matching private key | `traefik-callback.ai-platform.svc.cluster.local` (step 4 only), `traefik-introspection.ai-platform.svc.cluster.local` |
| `splunk-ca.pem` | Splunk management CA bundle (step 4 only) | `splunk-mgmt.example.com` |
| `model-ca.pem` | Model proxy CA bundle | `model-auth.provider.svc.cluster.local` |
| `oidc-ca.pem` | Keycloak CA bundle | `keycloak.provider.svc.cluster.local` |
| `gateway-ca.pem` | CA bundle for the client-facing probe in step 3 of this addendum | `oidc.apps.example.com` |

Create the additional Secrets and ConfigMaps. Run the shell commands in Bash.

```bash
set -e -o pipefail
ns=ai-platform
gateway=traefik               # Existing Deployment name.
public_svc=traefik-public     # Existing gateway Service on port 443.
public_port=https             # Existing Service port name, not the pod port name.
pki=/secure/path/to/pki

for kind in public private; do
  oc -n "$ns" create secret tls "ai-tier-extra-$kind" \
    --cert="$pki/$kind-fullchain.pem" --key="$pki/$kind.key" \
    --dry-run=client -o yaml | oc apply --server-side -f -
done
oc -n "$ns" create configmap ai-tier-extra-routes --from-file=ai-tier-extra-routes.yaml \
  --dry-run=client -o yaml | oc apply --server-side -f -
```

Run only one of the following commands to create `ai-tier-upstream-cas`.

For BYOLLM only, run:

```bash
oc -n "$ns" create configmap ai-tier-upstream-cas \
  --from-file=model.pem="$pki/model-ca.pem" --from-file=oidc.pem="$pki/oidc-ca.pem" \
  --dry-run=client -o yaml | oc apply --server-side -f -
```

If you also use the HTTPS callback in step 4, run this command instead:

```bash
oc -n "$ns" create configmap ai-tier-upstream-cas \
  --from-file=model.pem="$pki/model-ca.pem" --from-file=oidc.pem="$pki/oidc-ca.pem" \
  --from-file=splunk.pem="$pki/splunk-ca.pem" \
  --dry-run=client -o yaml | oc apply --server-side -f -
```

Merge the following into the existing Deployment manifest. Keep its other
arguments, mounts, and volumes. If the [file provider](https://doc.traefik.io/traefik/v3.6/reference/install-configuration/providers/others/file/)
is already enabled, add the file to that provider's existing configuration
mount. Do not add a second `directory` or set both `filename` and `directory`.

```yaml
# Add under spec.template.spec. Use the existing Traefik container name.
containers:
  - name: traefik
    args: # Append these arguments. Keep the existing ones.
      - --providers.file.directory=/etc/traefik/extra-routes
      - --entrypoints.splunk-callback.address=:9443  # Step 4 only.
      - --entrypoints.oidc-introspection.address=:9444
    volumeMounts: # Append these mounts.
      - {name: extra-routes, mountPath: /etc/traefik/extra-routes, readOnly: true}
      - {name: upstream-cas, mountPath: /etc/traefik/upstream-cas, readOnly: true}
      - {name: extra-public, mountPath: /etc/traefik/extra-public, readOnly: true}
      - {name: extra-private, mountPath: /etc/traefik/extra-private, readOnly: true}
volumes: # Append these volumes.
  - {name: extra-routes, configMap: {name: ai-tier-extra-routes}}
  - {name: upstream-cas, configMap: {name: ai-tier-upstream-cas}}
  - {name: extra-public, secret: {secretName: ai-tier-extra-public}}
  - {name: extra-private, secret: {secretName: ai-tier-extra-private}}
```

Before you apply the Deployment, add these rules to the gateway's ingress
NetworkPolicy. Allow only SAIA and SLIM on pod port 9443. Allow only the model
proxy on pod port 9444. Keep OpenShift router access to port 8443. If the HTTP
callback is in use, keep port 8080 open to the SAIA and SLIM pods until cutover
is complete. Keep its Traefik router, entrypoint, and Service during this time.

Replace the workload labels and namespace below. If no policy selects Traefik,
create a [NetworkPolicy](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
with these rules and all required existing rules. For port 8443, set the
namespace selector to match `policy-group.network.openshift.io/ingress: ""`.
Check other policies. A second policy can also allow access.

On OVN-Kubernetes, this is the OpenShift router selector. Keep it for a
`HostNetwork` router. Do not allow all host-network traffic. Check the active
publishing strategy before you change the policy. Replace `default` if another
Ingress Controller admits the passthrough Routes to Traefik.

```bash
oc -n openshift-ingress-operator get ingresscontroller default \
  -o jsonpath='{.status.endpointPublishingStrategy.type}{"\n"}'
```

```yaml
# Add under spec.ingress in the policy that selects Traefik pods.
# Step 4 only: the port 9443 rule.
- from:
    - podSelector: {matchLabels: {app: openshift-ai-platform-saia}}
    - podSelector: {matchLabels: {app: openshift-ai-platform-slim}}
  ports: [{protocol: TCP, port: 9443}]
- from:
    - podSelector: {matchLabels: {app: openshift-ai-platform-saia}}
    - podSelector: {matchLabels: {app: openshift-ai-platform-slim}}
  ports: [{protocol: TCP, port: 8080}] # Keep only while the HTTP callback is in use.
- from:
    - namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: provider}}
      podSelector: {matchLabels: {app: model-auth}}
  ports: [{protocol: TCP, port: 9444}]
```

Before you publish the OIDC Route, check which clients use the Keycloak
listener on port 8443. For a dedicated listener, allow only Traefik in the
Keycloak ingress NetworkPolicy. Select the Traefik namespace and pod labels
in the same `from` entry. If the listener is shared, keep access for required
clients. This can include the OpenShift router for an existing Route and
clients that fetch discovery data or signing keys. Test those clients after
you change the policy.

Network access does not give a client permission to set proxy headers. On a
shared listener, use Keycloak's `proxy-trusted-addresses` to trust only the
verified source addresses of Traefik and other approved reverse proxies.
Traefik pod IPs can change during a rollout. Use stable proxy source addresses
or a dedicated proxy CIDR. Do not trust the full pod CIDR. A pod in a trusted
range can send false `X-Forwarded-*` headers if it can reach the listener.
If you cannot limit header trust on a shared listener, do not publish the new
OIDC Route.

Apply the updated policy and Deployment with the tool that manages them. If
you manage them as plain manifests, apply the policy first:

```bash
oc -n "$ns" apply -f traefik-network-policy.yaml
```

Then check both public `/health` endpoints from a client that can reach the
gateway. Use your existing SAIA and SLIM hostnames and the CA of their
certificates. Both must return HTTP 200. If either check fails, restore the
previous ingress policy and fix router access before you continue. A curl
certificate error (exit code 60) comes from the client trust, not from the
policy.

```bash
existing_ca=/secure/path/to/existing-public-ca.pem
curl -fsS --max-time 10 --cacert "$existing_ca" -o /dev/null -w '%{http_code}\n' \
  https://saia-https.apps.example.com/health
curl -fsS --max-time 10 --cacert "$existing_ca" -o /dev/null -w '%{http_code}\n' \
  https://slim-https.apps.example.com/health
```

After both checks pass, apply the Deployment:

```bash
oc -n "$ns" apply -f traefik-deployment.yaml
oc -n "$ns" rollout status "deployment/$gateway" --timeout=180s
```

The commands below create Services. They fail if a name is already in use.
Create no OpenShift Routes for either private Service. Add DNS for the model
and OIDC hostnames to the OpenShift ingress address that serves SAIA and SLIM.

```bash
# Step 4 only: the traefik-callback Service.
oc -n "$ns" expose "deployment/$gateway" --name=traefik-callback \
  --type=ClusterIP --port=8443 --target-port=9443
oc -n "$ns" expose "deployment/$gateway" --name=traefik-introspection \
  --type=ClusterIP --port=8443 --target-port=9444
oc -n "$ns" create route passthrough ai-tier-model --service="$public_svc" \
  --port="$public_port" --hostname=model.apps.example.com --insecure-policy=None \
  --dry-run=client -o yaml | oc apply -f -
oc -n "$ns" create route passthrough ai-tier-oidc --service="$public_svc" \
  --port="$public_port" --hostname=oidc.apps.example.com --insecure-policy=None \
  --dry-run=client -o yaml | oc apply -f -
```

### 2. Configure the model proxy and AI Toolkit

- Set the model proxy's introspection URL to
  `https://traefik-introspection.ai-platform.svc.cluster.local:8443/realms/llm/protocol/openid-connect/token/introspect`.
  Use the authorized introspection client. The proxy must reject inactive
  tokens and enforce the intended issuer, audience, and scope. The client-facing
  OIDC Route does not publish admin, discovery, or introspection paths.
- In **AI Toolkit → Connections**, create a **Custom LLM** connection with
  OIDC. With AI Toolkit 6.1.0, enter `https://model.apps.example.com/v1` for
  the endpoint. The request on the wire must be `POST /v1/chat/completions`.
  Set the token URL to
  `https://oidc.apps.example.com/realms/llm/protocol/openid-connect/token`.
  Use the approved model and client credentials. If the connection test needs
  model discovery, allow only authenticated `GET /v1/models` on the model
  route. Do not open all of `/v1/`. Test the connection. Share it with SAIA and
  select it in **Settings → General → Model Runtime**.

### 3. Verify the BYOLLM routes

The BYOLLM routes do not use the Splunk issuer. You do not have to change the
issuer to use BYOLLM. SAIA and AI Toolkit still validate the Splunk token, so
these checks need a working Splunk callback. The HTTP callback from step 3 of
the main procedure works for this.

From a client that can reach the gateway, set the local path to `gateway-ca.pem`:

```bash
gateway_ca=/secure/path/to/gateway-ca.pem
curl -sS --max-time 10 --cacert "$gateway_ca" -o /dev/null -w '%{http_code}\n' \
  --data 'token=invalid-test-token' \
  https://oidc.apps.example.com/realms/llm/protocol/openid-connect/token/introspect  # 404
```

From an unapproved workload, confirm that the private introspection Service
is not reachable. Check the private HTTPS callback Service only if you created
it. Confirm that the model proxy rejects requests without a token.

Run this search with your BYOLLM connection name:

```spl
| makeresults
| ai prompt="Reply with only BYOLLM_OK" connection="customer-llm"
```

Run a separate SAIA chat with the same connection. Confirm both return a
complete answer. Check that Traefik routed the token, inference, and
introspection requests. Confirm that the provider accepted the token.
Do not log credentials, bearer tokens, or request bodies. Repeat the SAIA and
SLIM client checks in [4. Verify the setup](#4-verify-the-setup) to confirm
that the existing routes still work.

### 4. Move the Splunk callback to HTTPS (optional)

Do this step only if you need the HTTPS callback and can complete the live
test below on a non-production OpenShift cluster. If you cannot run the test,
or if you stop at any point in this step, keep the HTTP callback from
[3. Route Splunk callbacks through the private listener](#3-route-splunk-callbacks-through-the-private-listener).
The BYOLLM routes continue to work with it.

**Test the callback clients first.** Use a test environment with the same SAIA
and SLIM builds as production. Complete steps 1 to 3 of this addendum there,
including the step 4 only items. Do not run this test on the production search
head. Turn on the TLS connection events from
[5. Log TLS connections](#5-log-tls-connections) in the test environment. If
you cannot, use application logs that show successful callback requests.
In both cases, use application logs for the rejection checks below.

In the test environment:

1. Add the callback URL to `splunk.trustedIssuers` in the test installer
   configuration and run the install command. Set the test search head's
   `issuer_uri` to the callback URL, restart Splunk, and sign in again.
2. **Baseline.** Serve the valid private certificate. Use an AI Tier model
   for the SAIA chat and the Toolkit request. Do not use the BYOLLM connection
   for these callback tests. Both requests must succeed. Confirm that both
   clients used the HTTPS callback. Match the request time and callback DNS
   name in each client's logs. If TLS connection events are on, check for a
   successful `tls.setup` event on port 9443 for each pod IP. Fix any baseline
   failure before you continue.
3. **Untrusted CA.** Serve a certificate that has the callback DNS name as a
   SAN but comes from a CA that the SAIA and SLIM images do not trust.
4. **Wrong hostname.** Serve a certificate from a CA that the images trust,
   without the callback DNS name. Traefik
   [selects a certificate by SNI](https://doc.traefik.io/traefik/v3.6/reference/routing-configuration/http/tls/tls-certificates/#certificate-selection-sni).
   If no certificate matches, it serves the default certificate of its TLS
   store, or it rejects the handshake when strict SNI is on. For this case,
   remove the callback certificate, set the test certificate as the default
   certificate of the TLS store, and turn off strict SNI in the test
   environment.

For items 3 and 4, do these checks each time:

- Restart Traefik so that it loads the certificate. Delete the SAIA and SLIM
  pods so that they start with new connections and no cached state. Before
  you run these commands, make sure `oc config current-context` shows the test
  cluster.

  ```bash
  oc -n "$ns" rollout restart "deployment/$gateway"
  oc -n "$ns" rollout status "deployment/$gateway" --timeout=180s
  oc -n ai-platform delete pod -l 'app in (openshift-ai-platform-saia,openshift-ai-platform-slim)'
  ```

  Wait for the replacement pods to be Ready. Then record their IPs:

  ```bash
  oc -n ai-platform wait pod --for=condition=Ready --timeout=300s \
    -l 'app in (openshift-ai-platform-saia,openshift-ai-platform-slim)'
  oc -n ai-platform get pods -o wide -l 'app in (openshift-ai-platform-saia,openshift-ai-platform-slim)'
  ```

- From a SAIA API pod, confirm that Traefik presents the test certificate.
  The probe reads the certificate only and sends no request. The two
  fingerprints must be the same.

  ```bash
  pod='<SAIA API pod name>'
  container='<API container name>'
  oc -n ai-platform exec -i "$pod" -c "$container" -- python - <<'PY'
  import hashlib, socket, ssl

  host = "traefik-callback.ai-platform.svc.cluster.local"
  ctx = ssl.create_default_context()
  ctx.check_hostname = False
  ctx.verify_mode = ssl.CERT_NONE  # Read the certificate only.
  with socket.create_connection((host, 8443), timeout=10) as sock:
      with ctx.wrap_socket(sock, server_hostname=host) as tls:
          der = tls.getpeercert(binary_form=True)
  print(":".join(f"{b:02X}" for b in hashlib.sha256(der).digest()))
  PY
  openssl x509 -in /secure/path/to/test-certificate.pem -noout -fingerprint -sha256
  ```

- Send a SAIA chat and an AI Toolkit request to an AI Tier model. Both must
  fail. For each request, check the SAIA or SLIM application log. Match the
  request time and the callback hostname. For item 3, require a certificate
  verification error for an untrusted CA. For item 4, require a certificate
  verification error for a hostname mismatch. If TLS connection events are
  on, use the pod IP, callback hostname, and Traefik port 9443 to confirm
  which connection failed. A generic TLS failure or a token error is not a
  pass. An error from the certificate probe is not a pass.

5. Check the SLIM logs for a warning that certificate verification for
   outbound Splunk TLS is disabled.
6. Restore the valid certificate and the previous TLS store and SNI settings.
   Repeat the baseline on fresh connections. Both application requests must
   succeed through the HTTPS callback again.

If a client accepts a bad certificate, or SLIM logs the warning, keep the HTTP
callback and stop. Also stop if you cannot complete the live test or cannot
show the required certificate errors. The SLIM warning in step 1 of this
addendum is a known risk on AI Tier 1.0.1.

**Add the callback items to production.** Do this only if you left out the
step 4 only items in step 1 of this addendum. Keep the HTTP callback and the
current `issuer_uri`. Set `ns`, `gateway`, and `pki` as in step 1. Make the
changes in this order:

1. Get a new private certificate that has both private SANs from the file
   table. Run the Secret command from step 1 again.
2. Run the `ai-tier-upstream-cas` command from step 1 that adds `splunk.pem`.
3. Add the `splunk-callback` router, the `splunk-management` service, and the
   `splunk-tls` transport to `ai-tier-extra-routes.yaml`. Apply the
   `ai-tier-extra-routes` ConfigMap again.
4. Add the port 9443 rule to the Traefik ingress policy. Add the
   `splunk-callback` entrypoint argument to the Deployment. Apply the policy
   first and then the Deployment, as in step 1.
5. Restart Traefik so that all pods load the new certificate, CA file, and
   routes together. Then create the `traefik-callback` Service.

```bash
oc -n "$ns" rollout restart "deployment/$gateway"
oc -n "$ns" rollout status "deployment/$gateway" --timeout=180s
oc -n "$ns" expose "deployment/$gateway" --name=traefik-callback \
  --type=ClusterIP --port=8443 --target-port=9443
```

**Add the new issuer to AI Tier.** Add this entry to `splunk.trustedIssuers` in
the installer configuration. Keep the existing keys and the old issuer in the
list.

```yaml
splunk:
  trustedIssuers:
    - https://traefik-callback.ai-platform.svc.cluster.local:8443
```

Run `CONFIG_FILE=./my-openshift-cluster-config.yaml ./openshift_with_stack.sh install`
from the installer directory to apply the change. The allowlist does not
redirect traffic. Do not change `issuer_uri` yet. The two callback paths
validate tokens. They do not provide the REST paths for Agent Mode searches.

**Check the callback from the production pods.** Run the callback checks from a
SAIA API pod and a SLIM pod. If SAIA has more than one API deployment that uses
the callback, check each one. List the pods and container names. Use the API
container, not the SAIA Nginx container. The release images provide Python.
Check it in each selected container. The test uses the existing CA trust
store. Do not pass a CA file or change the container for this test.

```bash
oc -n ai-platform get pods -l 'app in (openshift-ai-platform-saia,openshift-ai-platform-slim)' \
  -o 'custom-columns=POD:.metadata.name,CONTAINERS:.spec.containers[*].name'

pod='<SAIA API or SLIM pod name>'
container='<API container name>'
oc -n ai-platform exec "$pod" -c "$container" -- python --version
oc -n ai-platform exec -i "$pod" -c "$container" -- python - <<'PY'
from http.client import HTTPSConnection

for path, expected in (
    ("/services/authorization/tokens-keys?output_mode=json", 200),
    ("/services/authentication/current-context", 401),
):
    conn = HTTPSConnection("traefik-callback.ai-platform.svc.cluster.local", 8443, timeout=10)
    try:
        conn.request("GET", path)
        status = conn.getresponse().status
    finally:
        conn.close()
    print(f"{path}: {status}")
    if status != expected:
        raise SystemExit(f"Expected HTTP {expected}")
PY
```

Expect 200 for the signing keys and 401 for current context without a token.
These checks test network access and Python certificate trust. They do not
show that the SAIA or SLIM application verifies certificates. The test
environment check covers that. Stop if either check fails.

**Change the issuer.** Only after the checks pass, save the old `issuer_uri`.
Set `issuer_uri` in the search head's `[oauth2_settings]` to the new private
callback URL. Restart Splunk as described in the
[Splunk trust instructions](https://splunk.github.io/splunk-ai-operator/connect/splunk-enterprise/).
Sign in again to get a fresh token. Confirm that SAIA and a Toolkit connection
to an AI Tier model use the HTTPS callback. Check the SLIM startup and request
logs for the certificate verification warning. The absence of a warning does
not prove verification. If you see this warning, stop and roll back. Set the
old `issuer_uri` again, restart Splunk, and sign in again. Keep the old
callback until you resolve the issue.

**Remove the old callback.** Remove the old issuer only after new tokens work
and no clients need the old issuer. Apply the updated `splunk.trustedIssuers`
with the same install command. Remove the HTTP callback Traefik router,
entrypoint, and Service. Remove the port 8080 ingress rule at the same time.

These steps check routing. They are not a FIPS qualification.
