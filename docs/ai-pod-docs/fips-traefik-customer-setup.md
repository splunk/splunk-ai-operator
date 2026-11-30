# Set up Traefik ingress for Splunk AI POD

Use this procedure to place an in-cluster Traefik gateway in front of SAIA and
Slim and to route their Splunk token-validation callbacks. Public TLS
terminates at Traefik. Traefik forwards HTTP to the existing SAIA and Slim
OpenShift Routes. SAIA and Slim send callbacks to a private Traefik listener;
Traefik connects to the Splunk management endpoint over certificate-verified
HTTPS on port 8089.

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
   linux/amd64 and set `GODEBUG=fips140=only`.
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
