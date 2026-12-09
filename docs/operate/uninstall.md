---
title: Uninstall AI tier
parent: Operate
nav_order: 5
description: "Remove AI tier and disconnect Splunk."
---

# Uninstall AI tier

1. In Splunk AI Assistant and the AI Toolkit, stop using the AI tier endpoints. Switch Splunk AI Assistant to Cloud Connected, or remove the AI tier connections.

2. Remove AI tier. Run the command from `tools/ai-tier-cluster-setup` with your configuration file. Each command asks you to confirm the cluster name.

   **Bare metal or VMs (k0s):**

   ```bash
   CONFIG_FILE=./my-cluster-config.yaml ./k0s_cluster_with_stack.sh delete
   ```

   `delete` removes all AI tier and Kubernetes resources, then stops and resets k0s on every node. The machines keep running.

   To also remove k0s data directories, kubelet, CNI, and Calico files, and flush iptables rules on the nodes, use `clean-all` instead of `delete`.

   **Cisco AI POD (OpenShift):**

   ```bash
   CONFIG_FILE=./my-openshift-cluster-config.yaml ./openshift_with_stack.sh clean-all
   ```

   `clean-all` removes what the installer created. It doesn't reset nodes or remove the OpenShift cluster.

3. Keep or delete the object storage bucket. Keep it if you plan to reinstall, because reinstalling with staged models is much faster.
