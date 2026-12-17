# Lean 3 cold-boot field test · 2026-12-17

**Result: FAILED.** This is a real Windows cold-boot test on a direct Ethernet connection, not a simulation.

## Test setup

- Candidate: `Lunagi-Lean3-Windows-x64-阶段候选.zip`
- Candidate identity: `single-14-lean3`
- Archive SHA-256: `04016fddf0215cb783067470c63a00fb3338d05364a26bf90caa8618f5161bc9`
- Network: direct Ethernet
- Procedure: full Windows shutdown, then power-on; no manual connection action during service startup.

## Observed behavior

1. The Windows service started at boot and became ready. The log records `machine=true`, `boot=true`, `pipe_ready=true`, with service startup reported as 200 ms.
2. After the Ethernet adapter and route became available, the client observed public Internet reachability.
3. The service classified the result as `network_outcome_external` / `public_not_owned`, rather than restoring or re-authenticating its previous campus session.
4. The UI displayed **network available, this device not authenticated / login required**.
5. A manual Connect request also returned `displayed_public_not_owned`. The recorded attempt completed in 45 ms and did not enter portal discovery, negotiation, ticket acquisition, or login.
6. A subsequent manual Disconnect recorded `owned_session=false`; no server-side logout was sent.

## What this establishes

- **Pass:** the Windows service is configured to start at boot and becomes ready.
- **Pass:** the machine's network interface and public connectivity recover after boot.
- **Fail:** the candidate does not automatically restore or re-establish the managed campus session in this scenario.
- **Fail:** after reboot, the client does not consider the prior session its own, so the user cannot manage it through the normal session path.

Public Internet reachability is not proof that Lunagi owns or has restored the campus session. The observed behavior is consistent with loss of session ownership across restart, but the precise protocol-level cause has not yet been established.

## Next investigation target

Trace which minimum session identity or server-side state survives a full shutdown, and determine whether the campus protocol permits safe reattachment. Do not treat a public-Internet probe alone as successful authentication, and do not send credentials merely because the UI cannot identify the previous session.

## Evidence handling

The original local diagnostic log was not uploaded. This report contains only the relevant, sanitized observations; credentials, account identifiers, local paths, and raw network diagnostics are excluded.
