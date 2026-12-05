---
name: ErnestoNet RouterOS-only scope
description: User's architecture constraint and its consequences for the ErnestoNet portal.
---

The user wants the complete ErnestoNet hosted on their MikroTik hEX E50UG, with no external application server, always-on computer, or external database. They have explicitly accepted a local container on that router, prefer SQLite, and allow InfinitePay as the only external integration. They request an extremely lightweight solution compatible with ARM32v5 and want storage/RAM needs validated before any router installation.

**Why:** the user explicitly confirmed the local-container architecture and reiterated that the customer portal, account creation, storage, subscriptions, device management, and admin panel all belong on the hEX itself.

**How to apply:** keep all app services and SQLite data on the hEX, place persistent container data on attached USB/SSD rather than the 128 MB NAND, and keep InfinitePay secrets server-side. Validate the container image's ARM target against the actual router before installation; official specs identify the device as ARM, but only a physical device test can confirm the exact image variant. User Manager supports profile validity and expiry disconnects, but the hEX's Level 4 license limits it to 20 active sessions. For the requested 30-day period, do not use `limit-uptime=30d` as a calendar expiry. Never treat the preview as proof of hardware compatibility.
