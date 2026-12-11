---
title: Operate
nav_order: 5
has_children: true
description: "Day-2 tasks: scale, upgrade, secure, back up, and uninstall AI Tier."
---

# Operate AI Tier

Tasks for running AI Tier after it's installed and connected.

| Task | Page |
|---|---|
| Add capacity | [Scale AI Tier](scale.md) |
| Move to a new AI Tier release | [Upgrade AI Tier](upgrade.md) |
| Harden for production, TLS, certificates | [Security](security.md) |
| Protect cluster state | [Back up and restore](backup-restore.md) |
| Remove AI Tier | [Uninstall AI Tier](uninstall.md) |

{: .note }
The k0s cluster that AI Tier installs has a single controller and isn't highly available in 1.0.1. Plan maintenance windows and backups with that in mind.
