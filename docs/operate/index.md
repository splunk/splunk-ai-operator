---
title: Operate
nav_order: 5
has_children: true
description: "Day-2 tasks: scale, upgrade, secure, back up, and uninstall AI tier."
---

# Operate AI tier

Tasks for running AI tier after it's installed and connected.

| Task | Page |
|---|---|
| Add capacity | [Scale AI tier](scale.md) |
| Move to a new AI tier release | [Upgrade AI tier](upgrade.md) |
| Harden for production, TLS, certificates | [Security](security.md) |
| Protect cluster state | [Back up and restore](backup-restore.md) |
| Remove AI tier | [Uninstall AI tier](uninstall.md) |

{: .note }
The k0s cluster that AI tier installs has a single controller and isn't highly available in 1.0.0. Plan maintenance windows and backups with that in mind.
