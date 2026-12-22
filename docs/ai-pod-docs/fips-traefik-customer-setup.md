# Set up Traefik ingress for Splunk AI POD

Use this procedure to place an in-cluster Traefik gateway in front of SAIA and
Slim and to route their Splunk token-validation callbacks. Public TLS
terminates at Traefik. Traefik forwards HTTP to the existing SAIA and Slim
OpenShift Routes. SAIA and Slim send callbacks to a private Traefik listener;
Traefik connects to the Splunk management endpoint over certificate-verified
HTTPS on port 8089.

For copyable OpenShift commands and YAML that also cover BYOLLM inference,
OIDC token issuance, and private token introspection, see the
[post-install Traefik example](traefik-post-install/README.md). It uses a
private HTTPS callback and the Traefik file provider. Choose one gateway
configuration; do not deploy both examples for the same hostnames.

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
