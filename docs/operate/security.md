---
title: Security
parent: Operate
nav_order: 3
description: "How AI Tier handles TLS, certificates, and trust, and what to review before production."
---

# Security

## How traffic is protected

| Path | Protection |
|---|---|
| Analysts' browsers and the search head to AI Tier | TLS, terminated at a gateway or load balancer you manage. See [Find your AI Tier endpoints](../connect/endpoints.md#give-ai-tier-an-https-address). |
| Gateway to AI Tier, and between AI Tier components | Plain HTTP inside your network. Workload mutual TLS isn't supported in 1.0.1. |
| AI Tier to your search head | HTTPS on the Splunk management port, to fetch token signing keys |
| Requests from Splunk | Accepted only with a token signed by a [trusted issuer](../connect/splunk-enterprise.md) |

Keep the network between your gateway and the AI Tier nodes trusted, for example with firewall rules that allow only the gateway to reach the NodePorts.

## Customer-managed ingress and certificates

You run the TLS gateway in front of AI Tier and supply its certificates. These pages list the routes, ports, health checks, and certificate requirements for that gateway:

- [Set up Traefik ingress on bare metal or VMs (k0s)](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/fips-traefik-customer-setup.md)
- [Set up Traefik ingress on a Cisco AI POD](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/fips-traefik-customer-setup.md)
- [Customer-managed ingress certificate requirements](https://github.com/splunk/splunk-ai-operator/blob/main/docs/splunk-ai-operator-docs/customer-managed-ingress-certificate-requirements.md)
- [Customer-managed ingress requirements](https://github.com/splunk/splunk-ai-operator/blob/main/docs/splunk-ai-operator-docs/customer-managed-fips-ingress-requirements.md)

The Traefik procedures also route the callbacks that AI Tier makes to Splunk through a private listener, and verify Splunk's certificate on that connection.

If your policy requires FIPS-validated cryptography at the boundary, use a gateway that meets your FIPS requirements. The Traefik procedures run Traefik in Go's strict FIPS mode (`GODEBUG=fips140=only`), but that setting alone doesn't make a deployment FIPS-qualified. AI Tier 1.0.1 itself doesn't make a FIPS claim.

## Before production

- Restrict who can reach the AI Tier endpoints, the Kubernetes API, and the nodes over SSH.
- Store the installer configuration file securely. It contains object storage credentials. Don't commit it to source control with real values.
- Set `images.registryInsecure: false` unless your registry really serves plain HTTP.
- Encrypt and restrict your object storage bucket. You manage it.
- On a Cisco AI POD, review [Security and production considerations](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/openshift-readme.md#security-and-production-considerations).
