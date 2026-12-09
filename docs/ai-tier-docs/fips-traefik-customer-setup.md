# Set up standalone Traefik ingress for AI-Tier

Use this procedure to route client traffic to SAIA and Slim through a standalone
Traefik gateway outside the k0s cluster, and to route SAIA and Slim callbacks to
external Splunk. TLS from clients terminates at Traefik on port `443`; Traefik
forwards HTTP to the private SAIA and Slim NodePorts. The workloads use a
private HTTP listener on Traefik port `8080`; Traefik opens a separate,
certificate-verified HTTPS connection to Splunk on port `8089`.

## Traffic flow

~~~mermaid
flowchart LR
  C[Browser or Splunk app] -->|HTTPS 443; TLS ends at Traefik| T[Standalone Traefik gateway]
  T -->|HTTP NodePort| A[SAIA]
  T -->|HTTP NodePort| L[Slim]
  A -->|HTTP private 8080| T
  L -->|HTTP private 8080| T
  T -->|Verified HTTPS 8089| S[External Splunk Enterprise]
~~~

Keep the public and private listeners separate. The public `websecure` listener
serves SAIA and Slim. The private `jwks` listener serves only the specific
Splunk management paths configured below. Do not send Splunk management paths
through the public SAIA fallback router.

## Route callbacks to Splunk

SAIA and Slim initiate HTTP requests to the private Traefik listener for token
validation and the other listed Splunk API calls. Traefik forwards each
allowlisted request over HTTPS to Splunk. Configure certificate-chain and
hostname verification on this upstream. Do not add a catch-all
`/services/*` route.

Configure these method/path pairs on the private HTTP listener on port `8080` to reach Splunk's verified HTTPS management endpoint on port `8089`:

| Method | Path |
|---|---|
| GET | `/services/authorization/tokens-keys` |
| GET | `/services/authentication/current-context` |
| GET | `/services/server/info` |
| GET | `/services/data/indexes` |
| GET | `/servicesNS/-/-/saved/searches` |
| GET | `/servicesNS/-/-/data/ui/views` |
| POST | `/services/search/jobs/export` |
| POST | `/servicesNS/nobody/system/search/v2/parser` |
| POST | `/servicesNS/nobody/system/search/v2/jobs/` |
| GET | `/servicesNS/nobody/system/search/v2/jobs/{numeric-sid}/` |
| POST | `/servicesNS/nobody/system/search/v2/jobs/{numeric-sid}/results` |
| POST | `/servicesNS/nobody/system/search/v2/jobs/{numeric-sid}/results_preview` |
| POST | `/servicesNS/nobody/system/search/v2/jobs/{numeric-sid}/control` |

Keep the private callback allowlist constrained to the method/path pairs required by the deployed SAIA and Slim workflows. Each route must use the same verified HTTPS upstream transport. Add another pair only after identifying the specific callback it serves.

The v2 search-job `results` router matches `POST` requests with a numeric SID containing a dot (for example, `123.0`). To verify route selection without credentials, use a dummy SID on the private listener: an HTTP 401 from Splunk confirms Traefik forwarded the request; a Traefik HTTP 404 means the route did not match. Do not send this management request to the public port `443`. These checks validate route selection, not an authenticated end-to-end search.

~~~sh
curl -sS -o /dev/null -w '%{http_code}' -X POST 'http://<TRAEFIK_PRIVATE_IP>:8080/servicesNS/nobody/system/search/v2/jobs/123.0/results'
~~~

Do not expose the private listener to the internet. Allow Traefik port `8080` only from the k0s node security group, and allow Splunk port `8089` only from the Traefik gateway security group.

## Setup procedure

Replace placeholders with values from your environment.

### Before you begin

- A healthy k0s AI-Tier deployment with SAIA and Slim installed.
- External Splunk Enterprise reachable from the Traefik host on management
  port `8089`.
- A client-facing DNS name and TLS certificate for Traefik. The certificate
  SAN must match the name used by browsers and Splunk apps.
- A Splunk management certificate and CA bundle. The certificate SAN must
  match the upstream name configured in Traefik.
- Network rules that allow client traffic to Traefik, Traefik traffic to the
  SAIA and Slim NodePorts, and Traefik traffic to Splunk `:8089`.
- Splunk administrator access and a valid Splunk entitlement. Install the
  Splunk AI Assistant and AI Toolkit apps if you will run the UI checks below.
- An approved Traefik image for your environment. The configuration below uses
  `GODEBUG=fips140=only`; this setting alone does not establish FIPS
  qualification of the image or cryptographic module. Confirm the image,
  linked module, and operating environment with your security owner.

### 1. Configure external Splunk

Use an existing Splunk Enterprise deployment outside the k0s cluster. Keep its
management endpoint on HTTPS port `8089`; allow that port only from the Traefik
gateway security group. Restrict Splunk Web port `8000` to administrator or
customer client networks.

If you will validate the SAIA and Slim application flows, install Python for
Scientific Computing, Splunk AI Toolkit, and Splunk AI Assistant using the
approved app deployment process. Use an account with the AITK role required by
your deployment policy. Do not share the Splunk administrator password with
the AI-Tier cluster.

#### Configure Splunk management TLS

Configure Splunk's management endpoint with a PEM server certificate and
private key. The certificate SAN must match the upstream identity Traefik uses.
Keep the private key readable only by the Splunk service account.

Example server.conf:

~~~ini
[sslConfig]
enableSplunkdSSL = true
serverCert = /opt/splunk/etc/auth/customer-splunk-server.pem
sslPassword = <certificate-passphrase>
sslRootCAPath = /opt/splunk/etc/auth/customer-root-bundle.pem
~~~

Keep management TLS enabled. Splunk documents enableSplunkdSSL as controlling TLS on the management port and warns against running it without TLS. See [Splunk server.conf TLS settings](https://help.splunk.com/en/data-management/splunk-enterprise-admin-manual/10.2/configuration-file-reference/10.2.0-configuration-file-reference/server.conf) and [configuring certificates for the management port](https://help.splunk.com/en/splunk-enterprise/administer/manage-users-and-security/9.0/secure-splunk-platform-communications-with-transport-layer-security-certificates/configure-tls-certificates-for-inter-splunk-communication).

#### Set the token issuer to the private proxy URL

Set Splunk's OAuth issuer to the same private Traefik URL that AI-Tier will
trust. SAIA and Slim use this listener for JWKS and current-context validation:

~~~ini
[oauth2_settings]
issuer_uri = http://<TRAEFIK_PRIVATE_IP>:8080
certFile = $SPLUNK_HOME/etc/auth/server.pem
sslPassword = <token-signing-certificate-passphrase>
~~~

The `certFile` in this stanza is the token-signing certificate. It is separate
from the management listener certificate in `server.conf`. Protect both
private keys. See [Splunk authentication.conf](https://help.splunk.com/en/splunk-enterprise/administer/admin-manual/10.2/configuration-file-reference/10.2.4-configuration-file-reference/authentication.conf).

Restart Splunk after changing server.conf or authentication.conf. Verify the management endpoint presents a valid chain and SAN from the Traefik host:

~~~bash
curl --cacert <SPLUNK_CA_BUNDLE> \
  'https://<SPLUNK_UPSTREAM_HOST>:8089/services/authorization/tokens-keys?output_mode=json'
~~~

Confirm the request returns HTTP 200 with certificate verification enabled.

### 2. Restrict network paths

Read the NodePorts from the deployed Services before configuring firewall rules
or Traefik upstreams. Existing installations can override the default ports:

~~~bash
kubectl get svc -n ai-platform
kubectl get svc <SAIA_SERVICE_NAME> <SLIM_SERVICE_NAME> -n ai-platform \
  -o custom-columns='NAME:.metadata.name,TYPE:.spec.type,PORTS:.spec.ports[*].port,NODEPORTS:.spec.ports[*].nodePort'
~~~

Use the reported ports as `<SAIA_NODEPORT>` and `<SLIM_NODEPORT>`. Apply the
following restrictions with your security groups or firewall rules:

| Destination | Port | Allowed source |
|---|---:|---|
| Traefik gateway | 443/TCP | Browser and Splunk app client networks |
| Traefik gateway private address | 8080/TCP | k0s node security group only |
| k0s SAIA NodePort | `<SAIA_NODEPORT>`/TCP | Traefik gateway security group only |
| k0s Slim NodePort | `<SLIM_NODEPORT>`/TCP | Traefik gateway security group only |
| External Splunk management | 8089/TCP | Traefik gateway security group only |
| Splunk Web | 8000/TCP | Administrator/customer CIDR only |

Allow Splunk port `8089` only from the Traefik gateway. Do not expose the
private Traefik listener on port `8080` to the internet.

### 3. Configure Traefik

Deploy Traefik on a gateway host outside the k0s cluster. Pin the approved
image by digest and retain the image provenance required by your deployment.
The routing steps below are independent of the image registry.

Set `GODEBUG=fips140=only` for Go strict FIPS mode. Go describes this as a
best-effort mode for testing, assessment, and debugging, not a production
setting. The runtime flag and a successful TLS handshake do not establish FIPS
qualification. Confirm the exact Go Cryptographic Module, build settings,
validation status, and approved operating environment with your security owner.
See [Go FIPS 140-3 guidance](https://go.dev/doc/security/fips140).

Start Traefik with separate public and private listeners. Replace the image,
private address, mounted configuration paths, and supplemental group ID with
your environment's values:

~~~bash
docker run -d --name traefik \
  --restart unless-stopped \
  --user appuser \
  --group-add <CONFIG_FILE_GROUP_ID> \
  --cap-drop ALL \
  --cap-add NET_BIND_SERVICE \
  --security-opt no-new-privileges:true \
  --env GODEBUG=fips140=only \
  --publish 443:443/tcp \
  --publish <TRAEFIK_PRIVATE_IP>:8080:8080/tcp \
  --volume /etc/traefik/traefik.yml:/etc/traefik/traefik.yml:ro \
  --volume /etc/traefik/dynamic/routes.yml:/etc/traefik/dynamic/routes.yml:ro \
  --volume /etc/traefik/certs:/etc/traefik/certs:ro \
  <TRAEFIK_IMAGE> \
  --configFile=/etc/traefik/traefik.yml
~~~

The supplemental group ID must grant the container user read access to mounted
configuration and certificate files. Mount private keys read-only and keep them
unreadable to other users.

Static configuration declares the listeners and file provider. The listener certificate and TLS options belong in the dynamic file-provider configuration, alongside the routers. This keeps the public 443 entrypoint and private non-TLS 8080 entrypoint separate:

~~~yaml
entryPoints:
  websecure:
    address: ":443"
  jwks:
    address: ":8080"
providers:
  file:
    filename: /etc/traefik/dynamic/routes.yml
    watch: true
accessLog: {}
~~~

In `/etc/traefik/dynamic/routes.yml`, define the customer listener certificate and minimum TLS version with the dynamic configuration. The `jwks` entrypoint intentionally has no TLS configuration:

~~~yaml
tls:
  certificates:
    - certFile: /etc/traefik/certs/traefik.crt
      keyFile: /etc/traefik/certs/traefik.key
  options:
    default:
      minVersion: VersionTLS12
~~~

See Traefik's official [file-provider](https://doc.traefik.io/traefik/reference/routing-configuration/other-providers/file/), [TLS certificate](https://doc.traefik.io/traefik/reference/routing-configuration/http/tls/tls-certificates/), and [TLS option](https://doc.traefik.io/traefik/reference/routing-configuration/http/tls/tls-options/) references for the static/dynamic configuration split.

Add the public routers and private callback routes to the file provider. SAIA
and Slim use HTTP backends. Set `<SPLUNK_WEB_ORIGIN>` to the exact Splunk Web
origin, including scheme, hostname, and port. The CORS middleware answers
browser `OPTIONS` preflights at Traefik. Enable credentials and use the explicit
origin and header allowlist below; do not use a wildcard origin with
credentials. Attach the middleware to the SAIA, Slim, and SAIA fallback
routers. This middleware answers preflight requests directly, so compare the
browser's `Access-Control-Request-Headers` with the configured allowlist for
the installed app versions and add any requested headers that are missing.
Do not assume that Traefik reflects future request headers automatically. See
Traefik's [Headers middleware CORS behavior](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/headers/).
The private callback routers use a verified HTTPS transport:

~~~yaml
http:
  middlewares:
    saia-browser-cors:
      headers:
        accessControlAllowOriginList:
          - <SPLUNK_WEB_ORIGIN>
        accessControlAllowMethods:
          - GET
          - POST
          - PUT
          - PATCH
          - DELETE
          - OPTIONS
        accessControlAllowHeaders:
          - Authorization
          - Content-Type
          - X-EC-Token
          - X-ES-Tenant-Bearer
          - X-Conversation-Key
          - X-Request-ID
          - X-Stack-URL-Legacy
          - Splunk-Client
          - X-Stack-URL
          - X-Requested-With
          - X-Admin-Preferences-Filename
          - request_id
        accessControlAllowCredentials: true
        addVaryHeader: true
  routers:
    saia-api-cors:
      rule: Host(`<TRAEFIK_FQDN>`) && PathPrefix(`/tenant-id-sok/saia-api-v2`)
      priority: 110
      entryPoints: [websecure]
      middlewares: [saia-browser-cors]
      service: saia
      tls: {}
    slim:
      rule: Host(`<TRAEFIK_FQDN>`) && PathPrefix(`/tenant/slim-api`)
      priority: 100
      entryPoints: [websecure]
      middlewares: [saia-browser-cors]
      service: slim
      tls: {}
    saia-fallback:
      rule: Host(`<TRAEFIK_FQDN>`) && PathPrefix(`/`)
      priority: 1
      entryPoints: [websecure]
      middlewares: [saia-browser-cors]
      service: saia
      tls: {}
    splunk-jwks:
      rule: Method("GET") && Path("/services/authorization/tokens-keys")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-current-context:
      rule: Method("GET") && Path("/services/authentication/current-context")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-server-info:
      rule: Method("GET") && Path("/services/server/info")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-data-indexes:
      rule: Method("GET") && Path("/services/data/indexes")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-saved-searches:
      rule: Method("GET") && Path("/servicesNS/-/-/saved/searches")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-data-views:
      rule: Method("GET") && Path("/servicesNS/-/-/data/ui/views")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-search-export:
      rule: Method("POST") && Path("/services/search/jobs/export")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-search-parser:
      rule: Method("POST") && Path("/servicesNS/nobody/system/search/v2/parser")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-search-jobs-create:
      rule: Method("POST") && Path("/servicesNS/nobody/system/search/v2/jobs/")
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-search-job-status:
      rule: Method("GET") && PathRegexp(`^/servicesNS/nobody/system/search/v2/jobs/[0-9]+\.[0-9]+/$`)
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-search-job-results:
      rule: Method("POST") && PathRegexp(`^/servicesNS/nobody/system/search/v2/jobs/[0-9]+\.[0-9]+/results$`)
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-search-job-results-preview:
      rule: Method("POST") && PathRegexp(`^/servicesNS/nobody/system/search/v2/jobs/[0-9]+\.[0-9]+/results_preview$`)
      entryPoints: [jwks]
      service: splunk-jwks
    splunk-search-job-control:
      rule: Method("POST") && PathRegexp(`^/servicesNS/nobody/system/search/v2/jobs/[0-9]+\.[0-9]+/control$`)
      entryPoints: [jwks]
      service: splunk-jwks
  services:
    saia:
      loadBalancer:
        servers:
          - url: http://<K0S_NODE_PRIVATE_IP>:<SAIA_NODEPORT>
    slim:
      loadBalancer:
        servers:
          - url: http://<K0S_NODE_PRIVATE_IP>:<SLIM_NODEPORT>
    splunk-jwks:
      loadBalancer:
        serversTransport: splunk-mgmt
        passHostHeader: false
        servers:
          - url: https://<SPLUNK_UPSTREAM_HOST>:8089
  serversTransports:
    splunk-mgmt:
      rootCAs:
        - /etc/traefik/certs/splunk-ca.crt
      serverName: <SPLUNK_UPSTREAM_HOST>
~~~

The callback service uses the URL scheme and port to open a new HTTPS connection to Splunk; `rootCAs` and `serverName` make certificate verification explicit. Keep `insecureSkipVerify` disabled (the default). The route forwards the original path and query string, and the service is constrained by exact method/path routers. Do not add a generic `ExternalName`, `/services/*` catch-all, or a Host-rewrite middleware without a separately reviewed requirement.

Set `serverName` to the DNS name or IP address present in the Splunk
certificate SAN. It is an identity value and must not include a URL scheme or
path.

The public routers use the SAIA path prefix `/tenant-id-sok/saia-api-v2` and
Slim path prefix `/tenant/slim-api`. Give the specific SAIA v2 and Slim routers
higher priority than the lower-priority SAIA fallback router. The fallback
routes `/health` and other unmatched paths for the configured Traefik hostname
to SAIA. Keep the Host match on every public router. Configure DNS so browsers
reach the public Traefik listener and Splunk apps can reach the private
listener where required. The listener certificate must cover the configured
hostname.

### 4. Configure the trusted issuer

Set `AIPlatform.spec.splunkConfiguration.trustedIssuers` to the same private
Traefik URL configured as Splunk's OAuth issuer:

~~~yaml
spec:
  splunkConfiguration:
    trustedIssuers:
      - http://<TRAEFIK_PRIVATE_IP>:8080
~~~

Do not add the direct Splunk `:8089` URL to the trusted issuer list. Reconcile
the AIPlatform and confirm the SAIA pod receives the configured
`SPLUNK_ISSUERS` value.

## Verify the setup

1. Confirm the gateway uses the selected Traefik image and
   `GODEBUG=fips140=only`. Treat this runtime setting as a configuration check,
   not FIPS qualification evidence.
2. From a client that trusts the listener CA, request
   `https://<TRAEFIK_FQDN>/health`. Confirm HTTP 200 and verify the certificate
   chain and hostname.
3. From the Traefik host, call the Splunk JWKS endpoint with the configured CA.
   Confirm HTTP 200 and certificate validation. From the SAIA and Slim
   workloads, request the private JWKS path; expect HTTP 200. An unauthenticated
   current-context request may return HTTP 401; the authenticated application
   flow should return HTTP 200.
4. Confirm the Splunk token `iss` matches
   `http://<TRAEFIK_PRIVATE_IP>:8080` and that
   `AIPlatform.spec.splunkConfiguration.trustedIssuers` has the same value.
5. In Splunk AI Assistant configuration, set the SAIA API URL to
   `https://<TRAEFIK_FQDN>` with no trailing slash. Save and confirm the
   health check succeeds. Open the assistant and confirm chat history loads.
6. In Splunk AI Toolkit → Connections, set the Splunk AI Tier endpoint to
   `https://<TRAEFIK_FQDN>/tenant/slim-api/v1alpha1`. Test the connection and
   load the model list.
7. To exercise the Slim inference and callback path, run this SPL from Splunk
   AI Toolkit Search:

   ~~~spl
   | makeresults
   | ai prompt="Reply exactly: Slim callback check" connection="gemma"
   ~~~

   Confirm an answer returns and Traefik logs show the callback requests to
   `/services/authorization/tokens-keys` and
   `/services/authentication/current-context` from the k0s node hosting Slim.
   Do not copy tokens into a terminal or share them.
8. Verify the method/path routes in Traefik logs. For the search-job `results`
   route, send the dummy-SID request shown above without credentials. A Splunk
   HTTP 401 confirms route matching and forwarding; it does not verify an
   authenticated search result.
9. Confirm the private listener is reachable only from the k0s node security
   group, and Splunk port `8089` only from the Traefik gateway.

The gateway-to-Splunk TLS session must validate the configured CA and
certificate SAN. Do not disable certificate verification to make a check pass.
