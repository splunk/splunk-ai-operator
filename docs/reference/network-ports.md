---
title: Network ports
parent: Reference
nav_order: 3
description: "Ports to open between cluster nodes, the installer host, Splunk, and browsers."
---

# Network ports

Open these ports before you install. If you use a load balancer, the search head and browsers connect to it, and it connects to the NodePorts.

<!-- BEGIN GENERATED: ports -->

| Port | From | To | Purpose |
|---|---|---|---|
| 22/TCP | Installer host | All nodes | SSH, used by the installer |
| 6443/TCP | Nodes, installer host | Controller | Kubernetes API |
| 2380/TCP | Controller | Controller | etcd peer traffic |
| 8132/TCP | Workers | Controller | k0s konnectivity tunnel |
| 10250/TCP | Controller | All nodes | kubelet |
| 179/TCP | All nodes | All nodes | Calico BGP |
| 4789/UDP | All nodes | All nodes | Calico VXLAN |
| 30080/TCP (default NodePort) | Load balancer, or analysts' browsers and the search head if you don't use one | Worker nodes | AI Assistant endpoint (SAIA API) |
| 30081/TCP (default NodePort) | Load balancer, or the search head if you don't use one | Worker nodes | AI Toolkit endpoint (SLIM) |
| Your load balancer's HTTPS port (usually 443) | Splunk search head, analysts' browsers | Load balancer | HTTPS access to the AI Tier endpoints |
| 8089/TCP (Splunk management port) | AI Tier worker nodes | Splunk search head | Verify the tokens Splunk signs |
| Your registry's port (usually 443) | All nodes | Container registry | Pull container images (your private registry when air-gapped) |
| Your object storage port (usually 443) | Installer host, all nodes | S3-compatible object storage | Model weights and runtime data |

<!-- END GENERATED: ports -->

## Splunk and browsers

- Your search head must reach the [AI Assistant and AI Toolkit endpoints](../connect/endpoints.md) over HTTPS.
- Analysts' browsers must reach the AI Assistant endpoint over HTTPS.
- AI Tier must reach your search head's management port to verify the tokens it signs.

If you [put AI Tier behind your load balancer](../connect/load-balancer.md), the search head and browsers connect to the load balancer, and the load balancer connects to the NodePorts.

## OpenShift

On a Cisco AI POD, OpenShift manages the cluster's internal ports. See [Network requirements](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-pod-docs/openshift-readme.md#network-requirements).
