# Lunagi research snapshot · 2026-12-17

This branch records the latest complete source archive currently available in the project workspace. It is a research candidate, not a production release.

## Candidate

- Archive: `Lunagi-Lean3-Windows-x64-阶段候选.zip`
- Archive SHA-256: `04016fddf0215cb783067470c63a00fb3338d05364a26bf90caa8618f5161bc9`
- Archive size: 7,523,169 bytes
- Contents: 168 entries, including source, tests, validation fixtures, licenses, README and a Windows x64 executable.
- Candidate lineage: Single 14 Cold 1.
- Runtime identity: `single-14-lean3`.

## Verification status

The archive records Go race tests (310 named cases including subtests; one skipped), Windows cross-vet and Windows x64 Go/WPF cross-build as passing. These are cloud/isolated and cross-build results. They do **not** establish real Windows execution, Microsoft Defender clearance, or real Wuyi University campus-network acceptance.

The candidate README reports a 3.31% reduction in the defined scheduling/session code envelope and 1.68% reduction in all Go/C# runtime source under its stated counting rules. The 50% target was not met.

## Important boundaries

- Do not describe this candidate as a finished or production-ready release.
- Keep `Single 14 Diag 1` and `Single 14 Cold 1` as rollback baselines.
- Do not upload credentials, account configuration, private logs, tokens, local paths, or unreviewed binaries as public source.
- The existing `main` branch and v3.1.1 product baseline are unchanged by this research branch.

## Original archive checksum

```text
04016fddf0215cb783067470c63a00fb3338d05364a26bf90caa8618f5161bc9  Lunagi-Lean3-Windows-x64-阶段候选.zip
```

The full source archive still needs to be imported into this branch. This commit is an index/trace record, not the source import itself.
