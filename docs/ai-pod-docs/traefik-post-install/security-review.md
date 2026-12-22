# Security review: OpenShift Traefik example

## Management and introspection exposure

- **Issue:** Exposure of Splunk management and token-introspection interfaces.
- **Location:** `openshift-gateway.yaml`, `network-policy.yaml`, and the `splunk-callback` and `oidc-introspection` routers.
- **Severity:** High.
- **Status:** Prevented in this example.
- **Action:** Use two separate ClusterIP listeners and allow only the required source workloads, methods, and paths. Do not publish either listener as an OpenShift Route.
- **Residual risk:** Other NetworkPolicies can also permit access. The customer must verify isolation and restrict access to the original Routes and provider Services.
- **Guided by:** CodeGuard `authorization-access-control`, `api-web-services`, and `iac-security`.

## Upstream verification and token handling

- **Issue:** Credential exposure if a proxy accepts an invalid upstream certificate or an unauthenticated request reaches a raw model backend.
- **Location:** `traefik-dynamic.yaml` and model-proxy configuration.
- **Severity:** High.
- **Status:** Mitigated.
- **Action:** Verify upstream CA and hostname for Splunk, the model provider, and Keycloak. Keep the model proxy's token checks and do not cache token responses. Limit Keycloak's trust in forwarded headers to the gateway.
- **Residual risk:** The gateway does not enforce the provider's token policy. The customer must verify that the model proxy rejects missing and inactive tokens and enforces the configured audience and scope.
- **Guided by:** CodeGuard `authentication-mfa`, `digital-certificates`, and `api-web-services`; [Traefik ServersTransport](https://doc.traefik.io/traefik/reference/routing-configuration/http/load-balancing/serverstransport/) and [Keycloak reverse proxies](https://www.keycloak.org/server/reverseproxy).

## Secrets and logs

- **Issue:** Disclosure of private keys, credentials, or bearer tokens.
- **Location:** `site.env.example`, `render.sh`, and Traefik deployment and access logs.
- **Severity:** High.
- **Status:** Mitigated.
- **Action:** Keep credentials and private keys out of the templates. Mount serving keys from Secrets. Record access status and router names without request headers or paths. Do not log token bodies.
- **Residual risk:** Restrict Secret and log access. Verify that upstream application, OpenShift router, and audit logs do not expose credentials.
- **Guided by:** CodeGuard `hardcoded-credentials`, `logging`, and `iac-security`.

## Internal HTTP and gateway image

- **Issue:** The documented internal HTTP hop does not encrypt application data; a mutable or unapproved gateway image can alter request handling.
- **Location:** HTTP upstream for SAIA and SLIM in `traefik-dynamic.yaml`; Traefik image in `openshift-gateway.yaml`.
- **Severity:** Medium.
- **Status:** Mitigated.
- **Action:** Keep that HTTP hop on the protected cluster network. Require a customer-approved image digest.
- **Residual risk:** If site policy requires encryption on every hop, use a site-approved HTTPS backend design. Verify image provenance and maintain the approved digest.
- **Guided by:** CodeGuard `privacy-data-protection`, `additional-cryptography`, and `supply-chain-security`; [OpenShift gateway reference](../fips-traefik-customer-setup.md).

## Browser access from another origin

- **Issue:** An overly broad CORS rule can let browsers share authenticated responses with unapproved sites.
- **Location:** `slim-cors` in `traefik-dynamic.yaml` and the installed SAIA CORS configuration.
- **Severity:** Medium.
- **Status:** Mitigated.
- **Action:** Limit SLIM CORS to the configured Splunk Web HTTPS origin. Use SAIA's application CORS behavior as in the OpenShift reference.
- **Residual risk:** Review SAIA CORS and verify allowed and denied browser origins in your site. CORS does not replace server-side authorization or network controls.
- **Guided by:** CodeGuard `client-side-web-security`; [Traefik Headers](https://doc.traefik.io/traefik/middlewares/http/headers/).
