---
name: ErnestoNet RouterOS-only scope
description: User's architecture constraint and its consequences for the ErnestoNet portal.
---

The user wants ErnestoNet hosted on the MikroTik, without an external application server, a computer running 24/7, or an external database. InfinitePay is the only permitted external integration. Their definitive specification says containers must not be a mandatory prerequisite; confirm whether a container running on the hEX itself is acceptable before choosing it.

**Why:** the user confirmed the system should run on the MikroTik and supplied a specification requiring an on-device design, with InfinitePay as the sole external service.

**How to apply:** distinguish RouterOS-native features from a local container. User Manager supports profile validity and exposes an end-time; its profile can disconnect a session when validity expires, but the hEX's Level 4 license limits User Manager to 20 active sessions. Do not claim native self-registration or automatic InfinitePay confirmation without verifying a secure flow. For the requested 30-day period, do not use `limit-uptime=30d` as a calendar expiry. Any live feature must be tested on the actual router; the preview is not evidence of hardware compatibility.
