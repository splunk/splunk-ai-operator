---
title: Put AI Tier behind your load balancer
parent: Connect Splunk
nav_order: 2
description: "Give analysts and Splunk a stable HTTPS address for AI Tier through your enterprise load balancer."
---

# Put AI Tier behind your load balancer

For production on bare metal or VMs, put the AI Tier endpoints behind your enterprise load balancer, such as F5, HAProxy, or a cloud load balancer. Analysts and your search head then use stable HTTPS addresses, and a failed node drops out of rotation automatically.

## How it works

![Analysts' browsers and the Splunk search head connect over HTTPS to your load balancer. It terminates TLS and forwards plain HTTP to the AI Tier worker nodes on NodePorts 30080 (AI Assistant) and 30081 (AI Toolkit).]({{ '/assets/diagrams/load-balancer.svg' | relative_url }})


The load balancer terminates TLS and forwards plain HTTP to the NodePorts. TLS passthrough isn't supported, because the NodePorts have no TLS listener.

## Before you begin

- You know the NodePorts from [Find your AI Tier endpoints](endpoints.md). The defaults are `30080` (AI Assistant) and `30081` (AI Toolkit).
- Firewall rules allow the load balancer to reach every worker node on those ports.
- Your network team has a DNS name and a TLS certificate for each endpoint, or one wildcard certificate. Analysts' browsers and the search head must trust the certificate authority.

## Steps

1. **Create two backend pools**, one per endpoint. Add every worker node.

   | Pool | Backend port | Protocol | Health check |
   |---|---|---|---|
   | AI Assistant | `30080` | HTTP | `GET /nginx_health`, expect `200` |
   | AI Toolkit | `30081` | HTTP | `GET /health`, expect `200` |

   An L4 load balancer that terminates TLS, such as an AWS NLB with a TLS listener, uses a TCP target group on the same ports instead.

2. **Create an HTTPS listener for each endpoint**, usually on port 443, with its DNS name and certificate. If you use a different port, include it in every URL you give to Splunk.

3. **Allow streaming.** Splunk AI Assistant streams its answers. Use HTTP/1.1, turn off response buffering, and set the timeout to at least 300 seconds.

4. **Check from the search head itself**, not only from your laptop. Search heads make server-side calls, so browser access alone isn't enough:

   ```bash
   curl -fsS -o /dev/null -w '%{http_code}\n' https://ai-assistant.example.com/nginx_health
   curl -fsS -o /dev/null -w '%{http_code}\n' https://ai-toolkit.example.com/health
   ```

   Both should print `200`.

5. **Use the HTTPS URLs** in [Set up Splunk AI Assistant](ai-assistant.md) and [Set up the AI Toolkit](ai-toolkit.md). The AI Toolkit URL ends in `/tenant/slim-api/v1alpha1`, for example `https://ai-toolkit.example.com/tenant/slim-api/v1alpha1`.

If you add or replace worker nodes, update the backend pools.

More examples, including HAProxy and AWS: [Enterprise load balancer](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/enterprise-loadbalancer.md).

## Next step

[Set up trust with your search head](splunk-enterprise.md).
