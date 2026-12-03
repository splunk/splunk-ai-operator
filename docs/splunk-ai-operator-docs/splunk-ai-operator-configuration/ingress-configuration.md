# Ingress Configuration for AIPlatform

This guide shows how to expose the AIPlatform inference API using Kubernetes Ingress.

For on-prem customer-managed FIPS ingress to the **SAIA** and **SLIM** endpoints
used by Splunk AI Assistant and Splunk AI Toolkit, see the
[customer-managed ingress investigation findings](../customer-managed-fips-ingress-requirements.md).
For gateway certificate ownership and verification requirements, see the
[customer-managed ingress certificate guide](../customer-managed-ingress-certificate-requirements.md).
The `AIPlatform.spec.ingress` configuration described here does not create the
SAIA or SLIM routes.

## Quick Start

**Enable external access with a custom domain:**

```yaml
apiVersion: ai.splunk.com/v1
kind: AIPlatform
metadata:
  name: my-ai-platform
spec:
  # ... other config ...
  ingress:
    enabled: true
    className: nginx  # Your Ingress controller (nginx, traefik, alb, etc.)
    hosts:
      - host: ai.mycompany.com
        paths:
          - path: /
            pathType: Prefix
```

After deployment:
1. Get the LoadBalancer IP: `kubectl get ingress my-ai-platform`
2. Point your DNS `ai.mycompany.com` to that IP
3. Access your AI API: `https://ai.mycompany.com/v1/chat`

## Why Use Ingress?

**Without Ingress:**
- Services only accessible inside Kubernetes cluster
- Need port-forwarding: `kubectl port-forward svc/my-platform-serve 8000:8000`
- Can't use custom domain names
- No HTTPS/TLS termination

**With Ingress:**
- ✅ Access from anywhere with your domain
- ✅ Automatic HTTPS with cert-manager
- ✅ One IP for multiple inference hostnames
- ✅ Path-based routing to Ray Serve
- ✅ Add authentication, rate limiting, CORS

## Overview

The operator creates an Ingress resource that routes inference traffic to Ray
Serve on port 8000. See
[Network access from the Ingress controller](#network-access-from-the-ingress-controller)
for the NetworkPolicy and controller namespace settings.

## Basic Configuration

```yaml
apiVersion: ai.splunk.com/v1
kind: AIPlatform
metadata:
  name: my-ai-platform
  namespace: ai-platform
spec:
  # ... other spec fields ...

  ingress:
    enabled: true
    className: nginx
    annotations:
      cert-manager.io/cluster-issuer: letsencrypt-prod
      nginx.ingress.kubernetes.io/ssl-redirect: "true"
    hosts:
      - host: ai.example.com
        paths:
          - path: /
            pathType: Prefix
    tls:
      - hosts:
          - ai.example.com
        secretName: ai-platform-tls
```

### Complete Example with Multiple Inference Hostnames

```yaml
apiVersion: ai.splunk.com/v1
kind: AIPlatform
metadata:
  name: my-ai-platform
  namespace: ai-platform
spec:
  # ... other spec fields ...

  ingress:
    enabled: true
    className: nginx
    annotations:
      # TLS annotations
      cert-manager.io/cluster-issuer: letsencrypt-prod

      # Rate limiting
      nginx.ingress.kubernetes.io/limit-rps: "100"

      # CORS settings
      nginx.ingress.kubernetes.io/enable-cors: "true"
      nginx.ingress.kubernetes.io/cors-allow-origin: "*"

      # Timeouts (important for long-running AI inference)
      nginx.ingress.kubernetes.io/proxy-read-timeout: "300"
      nginx.ingress.kubernetes.io/proxy-send-timeout: "300"

    hosts:
      # Main inference endpoint
      - host: inference.example.com
        paths:
          - path: /
            pathType: Prefix

      # Alternate inference hostname
      - host: inference-alt.example.com
        paths:
          - path: /v1
            pathType: Prefix

    tls:
      - hosts:
          - inference.example.com
        secretName: inference-tls
      - hosts:
          - inference-alt.example.com
        secretName: inference-alt-tls
```

## Path Routing

The operator selects the backend from the path configured in the Ingress.

| Configured path | Backend | Service port | Ingress controller access |
|-----------------|---------|--------------|---------------------------|
| `/` or a custom inference path | Ray Serve | 8000 | Allowed for configured Ingress peers |
| `/dashboard` or `/dashboard/*` | Ray dashboard | 8265 | Blocked by the Ray NetworkPolicy |
| `/weaviate` or `/weaviate/*` | Weaviate | 80 | Blocked by the Weaviate NetworkPolicy |

Choose paths that your Ray Serve application handles. See
[Network access from the Ingress controller](#network-access-from-the-ingress-controller)
for controller access and diagnostic options.

### Custom Path Examples

```yaml
spec:
  ingress:
    enabled: true
    hosts:
      - host: ai.example.com
        paths:
          # Prefix served by the Ray application
          - path: /v1
            pathType: Prefix

          # Exact endpoint served by the Ray application
          - path: /api/inference
            pathType: Exact
```

## IngressSpec Fields

### `enabled` (bool)
Enable or disable Ingress creation. When disabled, any existing Ingress will be deleted.

```yaml
ingress:
  enabled: true
```

### `className` (string)
Ingress class to use (e.g., `nginx`, `traefik`, `alb`).

```yaml
ingress:
  className: nginx
```

### `annotations` (map[string]string)
Annotations to add to the Ingress resource. Use these for configuring your Ingress controller.

```yaml
ingress:
  annotations:
    nginx.ingress.kubernetes.io/rewrite-target: /
    cert-manager.io/cluster-issuer: letsencrypt-prod
```

### `hosts` ([]IngressHost)
List of hosts and their path configurations.

```yaml
ingress:
  hosts:
    - host: ai.example.com
      paths:
        - path: /
          pathType: Prefix
```

#### IngressHost Fields

- **`host`** (string) - The fully qualified domain name
- **`paths`** ([]IngressPath) - List of paths for this host

#### IngressPath Fields

- **`path`** (string) - URL path served by the application (e.g., `/`, `/v1`)
- **`pathType`** (string) - Type of path matching:
  - `Prefix` - Match path prefix (recommended)
  - `Exact` - Match exact path only
  - `ImplementationSpecific` - Depends on Ingress controller

### `tls` ([]IngressTLS)
TLS configuration for HTTPS.

```yaml
ingress:
  tls:
    - hosts:
        - ai.example.com
      secretName: ai-platform-tls
```

#### IngressTLS Fields

- **`hosts`** ([]string) - List of hosts covered by this certificate
- **`secretName`** (string) - Name of the TLS Secret containing cert and key

## Common Ingress Controller Examples

### NGINX Ingress Controller

```yaml
ingress:
  enabled: true
  className: nginx
  annotations:
    # SSL configuration
    nginx.ingress.kubernetes.io/ssl-redirect: "true"
    nginx.ingress.kubernetes.io/force-ssl-redirect: "true"

    # Timeouts for long-running inference
    nginx.ingress.kubernetes.io/proxy-read-timeout: "600"
    nginx.ingress.kubernetes.io/proxy-send-timeout: "600"

    # Request size limits (for large model inputs)
    nginx.ingress.kubernetes.io/proxy-body-size: "100m"

    # Rate limiting
    nginx.ingress.kubernetes.io/limit-rps: "50"
```

### AWS ALB Ingress Controller

```yaml
ingress:
  enabled: true
  className: alb
  annotations:
    alb.ingress.kubernetes.io/scheme: internet-facing
    alb.ingress.kubernetes.io/target-type: ip
    alb.ingress.kubernetes.io/listen-ports: '[{"HTTP": 80}, {"HTTPS": 443}]'
    alb.ingress.kubernetes.io/ssl-redirect: "443"
    alb.ingress.kubernetes.io/certificate-arn: arn:aws:acm:us-west-2:123456789012:certificate/abc123
```

### Traefik

```yaml
ingress:
  enabled: true
  className: traefik
  annotations:
    traefik.ingress.kubernetes.io/router.entrypoints: websecure
    traefik.ingress.kubernetes.io/router.tls: "true"
```

## TLS/HTTPS Configuration

### Using cert-manager

```yaml
ingress:
  enabled: true
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
  hosts:
    - host: ai.example.com
      paths:
        - path: /
          pathType: Prefix
  tls:
    - hosts:
        - ai.example.com
      secretName: ai-platform-tls  # cert-manager will create this
```

### Using Pre-existing TLS Secret

```yaml
# First create the secret:
# kubectl create secret tls ai-platform-tls \
#   --cert=path/to/cert.pem \
#   --key=path/to/key.pem

ingress:
  enabled: true
  hosts:
    - host: ai.example.com
      paths:
        - path: /
          pathType: Prefix
  tls:
    - hosts:
        - ai.example.com
      secretName: ai-platform-tls
```

## Disabling Ingress

To disable Ingress and remove the resource:

```yaml
spec:
  ingress:
    enabled: false
```

Or simply omit the `ingress` field entirely.

## Network access from the Ingress controller

The operator creates the NetworkPolicy `<platform-name>-ray-trusted-access` for
the Ray head and worker pods. Ray Serve (port 8000) does not authenticate
callers, so this policy limits access to:

- Pods in the AIPlatform namespace, such as SAIA and SLIM.
- The KubeRay operator, which checks the Serve proxy of the Ray head pod.

When `spec.ingress.enabled` is `true`, a separate
`<platform-name>-ray-serve-ingress` policy admits these peers to port 8000 on
verified RayClusters belonging to that AIPlatform:

- The OpenShift router, by the `policy-group.network.openshift.io/ingress: ""`
  namespace label.
- Pods in the namespace set in the operator's `INGRESS_CONTROLLER_NAMESPACE`
  environment variable.

This policy uses KubeRay's existing Pod labels. It includes an owned
replacement RayCluster as soon as it exists and retains the old cluster until
its deletion begins. For standard Ray Pod templates, the policy change requires
no Pod restart. When upgrading, wait for all operator-managed Ray policies in
the namespace to reconcile before relying on the narrower external access.

KubeRay owns the `ray.io/cluster`, `ray.io/is-ray-node`, and
`app.kubernetes.io/created-by` labels on Ray Pods. If a legacy Ray template or
Pod conflicts with the verified cluster identity, the operator emits
`RayServeIngressLabelConflict` and withholds the external allowance for that
cluster until the conflict clears.

For an Ingress controller other than the OpenShift router, set
`ingressControllerNamespace` in the values of the `splunk-ai-operator` Helm
chart, for example:

```yaml
ingressControllerNamespace: ingress-nginx
```

If `spec.ingress` is enabled and this variable is not set, the operator emits an
`IngressControllerNamespaceNotSet` Warning event when it creates or updates the
policy. Requests typically return a 504 Gateway Timeout when the policy blocks
traffic from the controller's namespace.

The Ingress can't reach the Ray dashboard or Weaviate. The operator's
NetworkPolicies admit the KubeRay operator and Ray pods in the AIPlatform
namespace to the Ray dashboard (port 8265), and only pods labelled
`ai.splunk.com/vector-db-client: "true"` (the SAIA pods) to Weaviate.
Use `kubectl port-forward` for diagnostic access to these backends.

## Events

The operator emits the following events for Ingress management:

| Event | Type | Description |
|-------|------|-------------|
| `IngressCreating` | Normal | Starting to create Ingress resource |
| `IngressCreated` | Normal | Ingress resource created successfully |
| `IngressCreationFailed` | Warning | Failed to create/update Ingress |
| `IngressControllerNamespaceNotSet` | Warning | With ingress enabled and `INGRESS_CONTROLLER_NAMESPACE` unset, the Ray Serve policy adds only the OpenShift router as an Ingress peer. |
| `RayServeIngressLabelConflict` | Warning | A legacy Ray template or Pod conflicts with a verified cluster label. The operator withholds external access to that cluster. |

## Troubleshooting

### Check Ingress Status

```bash
# View Ingress resource
kubectl get ingress -n ai-platform

# Describe for events and status
kubectl describe ingress <platform-name> -n ai-platform

# Check Ingress controller logs
kubectl logs -n ingress-nginx deployment/ingress-nginx-controller
```

### Check Events

```bash
# View operator events for Ingress
kubectl get events -n ai-platform --field-selector involvedObject.name=<platform-name>,reason=IngressCreating
kubectl get events -n ai-platform --field-selector involvedObject.name=<platform-name>,reason=IngressCreated
kubectl get events -n ai-platform --field-selector involvedObject.name=<platform-name>,reason=IngressCreationFailed
```

### Common Issues

**Issue**: Ingress created but not routing traffic
- Check that the Ingress controller is installed and running
- Verify the `className` matches your Ingress controller
- Check service endpoints: `kubectl get endpoints -n ai-platform`

**Issue**: TLS certificate not working
- Verify cert-manager is installed (if using cert-manager)
- Check Certificate resource: `kubectl get certificate -n ai-platform`
- Check cert-manager logs for certificate issuance errors

**Issue**: 502/504 Gateway errors
- Check that the Ray NetworkPolicy admits your Ingress controller:
  `kubectl get networkpolicy <platform-name>-ray-serve-ingress -n ai-platform -o yaml`.
  See [Network access from the Ingress controller](#network-access-from-the-ingress-controller).
- Check Ray Serve service is ready: `kubectl get svc <platform-name>-serve -n ai-platform`
- Increase timeout annotations (see NGINX example above)
- Check Ray Serve pod logs for application errors

## Best Practices

1. **Always use TLS in production** - Configure valid certificates
2. **Set appropriate timeouts** - AI inference can take time, increase timeouts
3. **Configure rate limiting** - Protect your infrastructure from overload
4. **Use request size limits** - Prevent memory exhaustion from large payloads
5. **Monitor Ingress metrics** - Watch request rates, latencies, and errors
6. **Use separate hostnames** - Give distinct inference entry points clear names

## Security Considerations

- **Dashboard diagnostics** - Use `kubectl port-forward` to access the Ray Dashboard
- **Use authentication** - Add auth annotations for your Ingress controller
- **Enable SSL/TLS** - Always encrypt traffic in production
- **Network policies** - The operator limits which pods can reach Ray and Weaviate; see [Network access from the Ingress controller](#network-access-from-the-ingress-controller)

## Example: Production Setup

```yaml
apiVersion: ai.splunk.com/v1
kind: AIPlatform
metadata:
  name: prod-ai-platform
  namespace: ai-platform
spec:
  # ... other spec fields ...

  ingress:
    enabled: true
    className: nginx
    annotations:
      # TLS
      cert-manager.io/cluster-issuer: letsencrypt-prod
      nginx.ingress.kubernetes.io/ssl-redirect: "true"

      # Security
      nginx.ingress.kubernetes.io/auth-type: basic
      nginx.ingress.kubernetes.io/auth-secret: ai-platform-auth

      # Performance
      nginx.ingress.kubernetes.io/proxy-read-timeout: "600"
      nginx.ingress.kubernetes.io/proxy-body-size: "50m"
      nginx.ingress.kubernetes.io/limit-rps: "100"

      # Monitoring
      nginx.ingress.kubernetes.io/enable-access-log: "true"

    hosts:
      # Only expose inference endpoint publicly
      - host: inference.prod.example.com
        paths:
          - path: /
            pathType: Prefix

    tls:
      - hosts:
          - inference.prod.example.com
        secretName: prod-inference-tls
```

## Integration with MTLSConfig

The Ingress feature works alongside MTLSConfig for comprehensive security:

- **Ingress** handles external TLS termination (client → Ingress)
- **MTLSConfig** handles internal mTLS (Ingress → services)

```yaml
spec:
  # External TLS via Ingress
  ingress:
    enabled: true
    tls:
      - hosts:
          - ai.example.com
        secretName: external-tls

  # Internal mTLS between services
  mtls:
    enabled: true
    termination: operator
    issuerRef:
      name: internal-ca
      kind: ClusterIssuer
```
