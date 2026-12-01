---
name: ErnestoNet RouterOS-only scope
description: User's architecture constraint and its consequences for the ErnestoNet portal.
---

The user chose to run ErnestoNet exclusively on the MikroTik, with no separate backend.

**Why:** the user explicitly selected “Somente MikroTik” after being told that RouterOS serves static HotSpot files and scripts but does not host a typical app server or transactional customer/payment database.

**How to apply:** keep HotSpot pages and RouterOS scripts local. Do not claim automated PIX creation/confirmation, self-service account management, calendar-based subscription expiry, or a live admin console unless the user later authorizes a trusted backend and selects a gateway.
