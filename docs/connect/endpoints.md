---
title: Find your AI Tier endpoints
parent: Connect Splunk
nav_order: 1
description: "Find the two addresses Splunk uses to reach AI Tier, and give them HTTPS."
---

# Find your AI Tier endpoints

Splunk uses two AI Tier endpoints:

| Endpoint | Used by | Called from | Also called |
|---|---|---|---|
| **AI Assistant endpoint** | Splunk AI Assistant | Analysts' browsers and the search head | SAIA API |
| **AI Toolkit endpoint** | The AI Toolkit `ai` command and `apply CDTSM` | The search head | SLIM service |

Analysts' browsers call the AI Assistant endpoint directly, so it must be reachable from your users' network, not only from the search head.

## Find the endpoints

### Bare metal or VMs (k0s)

By default the installer exposes both endpoints as NodePorts on every worker node:

| Endpoint | Default NodePort | URL to use |
|---|---|---|
| AI Assistant | `30080` | `http://<worker-node-address>:30080` |
| AI Toolkit | `30081` | `http://<worker-node-address>:30081/tenant/slim-api/v1alpha1` |

The AI Toolkit URL must end in `/tenant/slim-api/v1alpha1`. The ports are set by `aiPlatform.serviceTemplate.nodePort` and `slimNodePort` in your configuration. To confirm them, on the installer host with `KUBECONFIG` set as in [Check the platform](../install/verify.md):

```bash
kubectl get svc -n ai-platform | grep -E 'saia-saia-service|slim-slim-service'
```

In the `PORT(S)` column, `8080:30080/TCP` means NodePort `30080`.

### Cisco AI POD (OpenShift)

The installer prints both endpoints when it finishes. To print them again:

```bash
AI_NAMESPACE="$(yq eval '.kubernetes.namespace // "ai-platform"' "$CONFIG_FILE")"
SAIA_HOST="$(oc get route saia -n "$AI_NAMESPACE" -o jsonpath='{.spec.host}')"
SLIM_HOST="$(oc get route slim -n "$AI_NAMESPACE" -o jsonpath='{.spec.host}')"
printf 'AI Assistant: http://%s\n' "$SAIA_HOST"
printf 'AI Toolkit:   http://%s/tenant/slim-api/v1alpha1\n' "$SLIM_HOST"
```

Both Routes must be turned on in your configuration (`openshift.routes.saia.enabled` and `openshift.routes.slim.enabled`).

## Give AI Tier an HTTPS address

Both endpoints serve plain HTTP: the NodePorts on k0s, and the Routes on OpenShift. Splunk Web uses HTTPS, and browsers block an HTTPS page from calling an HTTP address. So before you connect the apps, put a TLS-terminating gateway that you manage in front of AI Tier:

- [Put AI Tier behind your load balancer](load-balancer.md). This is the usual choice on bare metal or VMs.
- A Traefik gateway. Follow the procedure for your path: [Traefik on bare metal or VMs (k0s)](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/fips-traefik-customer-setup.md) or [Traefik on a Cisco AI POD](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/fips-traefik-customer-setup.md).
- Another ingress gateway or reverse proxy in front of the OpenShift Routes or NodePorts. The requirements are in [Customer-managed ingress certificate requirements](https://github.com/splunk/splunk-ai-operator/blob/main/docs/splunk-ai-operator-docs/customer-managed-ingress-certificate-requirements.md).

In every case, the gateway terminates TLS and forwards plain HTTP to AI Tier. Keep the `/tenant/slim-api/v1alpha1` path intact for the AI Toolkit endpoint.

SSH tunnels and port-forwarding work for a quick test by one person, but not for analysts.

## Write down

- The AI Assistant endpoint's HTTPS URL, for example `https://ai-assistant.example.com`.
- The AI Toolkit endpoint's HTTPS URL, for example `https://ai-toolkit.example.com/tenant/slim-api/v1alpha1`.
- The certificate authority that signed the gateway's certificate, if it's private. Analysts' browsers and the search head have to trust it.

## Next step

[Put AI Tier behind your load balancer](load-balancer.md) if you haven't set up HTTPS yet. Otherwise, [set up trust with your search head](splunk-enterprise.md).
