# Lunagi research snapshot · 2026-12-17

This branch contains the Lean 3 candidate's source snapshot and research record. It is a research candidate, not a production release.

## Candidate

- Archive: `Lunagi-Lean3-Windows-x64-阶段候选.zip`
- Archive SHA-256: `04016fddf0215cb783067470c63a00fb3338d05364a26bf90caa8618f5161bc9`
- Archive size: 7,523,169 bytes
- Archive contents: 168 entries.
- GitHub source import: **167 of 168 entries imported** under [lean3/](lean3/), including application source, Go tests, WPF tests, validation scripts and results, licenses, documentation, and image/icon assets.
- Binary exclusion: `build/Lunagi.exe` (11,754,496 bytes) is not included in the Git tree. No executable release asset was uploaded.
- All 167 imported file blobs were checked against the archive's Git blob SHA-1 values. The original archive SHA-256 above was independently verified in the project workspace.
- Candidate lineage: Single 14 Cold 1.
- Runtime identity: `single-14-lean3`.

## Verification status

The archive records Go race tests (310 named cases including subtests; one skipped), Windows cross-vet and Windows x64 Go/WPF cross-build as passing. These are cloud/isolated and cross-build results. They do **not** establish real Windows execution, Microsoft Defender clearance, or real Wuyi University campus-network acceptance.

The candidate README reports a 3.31% reduction in the defined scheduling/session code envelope and 1.68% reduction in all Go/C# runtime source under its stated counting rules. The 50% target was not met.

## Latest real-world test: cold boot

A full Windows shutdown and cold boot on direct Ethernet was tested on 2026-12-17. The service started successfully and public connectivity returned, but the candidate classified the connection as external/not owned. The UI continued to indicate that the local machine was not authenticated. A manual Connect request did not enter portal discovery or credential submission, and Disconnect found no owned session.

**Cold-boot session restoration: failed.** The exact protocol-level cause remains unconfirmed. See [BOOT_TEST.md](BOOT_TEST.md) for the sanitized observations and next investigation target.

## Important boundaries

- Do not describe this candidate as a finished or production-ready release.
- Keep `Single 14 Diag 1` and `Single 14 Cold 1` as rollback baselines.
- Do not upload credentials, account configuration, private logs, tokens, local paths, or unreviewed binaries as public source.
- The existing `main` branch and v3.1.1 product baseline are unchanged by this research branch.
- The public source snapshot intentionally excludes the candidate EXE; do not treat the source import as a distributable installer.

## Original archive checksum

```text
04016fddf0215cb783067470c63a00fb3338d05364a26bf90caa8618f5161bc9  Lunagi-Lean3-Windows-x64-阶段候选.zip
```
