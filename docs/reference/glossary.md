---
title: Glossary
parent: Reference
nav_order: 8
description: "AI tier terms and product names."
---

# Glossary

### AI Assistant endpoint
The AI tier address that Splunk AI Assistant sends requests to. It's served by the SAIA API. See [Find your AI tier endpoints](../connect/endpoints.md).

### AI tier
Splunk software that runs supported Splunk AI capabilities on a Kubernetes cluster you control. Also called Splunk AI tier.

### AI Toolkit endpoint
The AI tier address that the AI Toolkit sends `ai` and `apply CDTSM` requests to. It's served by the SLIM service.

### AIPlatform
The Kubernetes custom resource that describes an AI tier platform. See [Operator API](operator-api.md).

### Air-gapped
A deployment where the cluster nodes have no internet access. An installer host stages content for them.

### CDTSM
The Cisco Deep Time Series Model, a forecasting model hosted in AI tier. You use it through `apply CDTSM` in the AI Toolkit.

### Cisco AI POD for Splunk
Cisco hardware (UCS servers with NVIDIA RTX PRO 6000 GPUs, running OpenShift) qualified to run AI tier. AI POD is the hardware. AI tier is the software.

### Cloud Connected
The alternative to AI tier, where Splunk Cloud runs the AI services for your Splunk Enterprise deployment.

### Connected
A deployment where the installer host and cluster nodes can reach the internet during install.

### Git ref
The name of the version of the installer you download from GitHub, such as a tag or branch. Each AI tier release documents exactly one. See [Compatibility matrix](compatibility.md).

### Installer host
The machine that runs the AI tier installer: Linux, or a Mac for connected AI POD installs. It isn't part of the cluster.

### Issuer
The name of the Splunk deployment that signed a token. Splunk Enterprise puts it in every token it sends to AI tier. AI tier accepts tokens only from issuers on its trusted list. See [Set up trust with your search head](../connect/splunk-enterprise.md).

### k0s
A lightweight Kubernetes distribution. On bare metal or VMs, the AI tier installer builds a k0s cluster for you.

### NodePort
A port, in the range 30000–32767, that Kubernetes opens on every node to reach a service. On k0s, the AI tier endpoints are NodePorts unless you put a load balancer in front.

### Qualified
Tested and supported by Splunk for this release. "Not qualified" means it hasn't been tested, so Splunk Support can't guarantee it works, even if it might.

### Ray Serve
The model serving framework AI tier uses to run models on GPU workers.

### Route
The OpenShift object that exposes a service at a host name. On a Cisco AI POD, the AI tier endpoints are Routes.

### SAIA
Short for Splunk AI Assistant. "SAIA app" means the Splunk app. "SAIA API" means the AI tier service it talks to, the AI Assistant endpoint.

### Scale factor
An AI tier setting that runs more model replicas on more GPUs, to serve more requests. See [Scale AI tier](../operate/scale.md).

### SLIM service
The AI tier service behind the AI Toolkit endpoint.

### Splunk AI Assistant
The Splunk app that answers questions in natural language and writes SPL. With AI tier, it sends requests to the AI Assistant endpoint.

### Splunk AI Operator
The Kubernetes operator that deploys and manages AI tier.

### Splunk AI Toolkit
The Splunk app, also called AITK, that provides the `ai` command, CDTSM, and LLM connections.

### Splunk Operator for Kubernetes
The operator, also called SOK, that runs Splunk Enterprise on Kubernetes. AI tier uses it for the optional in-cluster Splunk. Docs: [splunk.github.io/splunk-operator](https://splunk.github.io/splunk-operator/).

### Your own LLM
An LLM endpoint you provide, used by Splunk AI Assistant through an AI Toolkit connection. Also called BYO LLM. See [Use your own LLM](../connect/byo-llm.md).
