# AGENTS.md

## Testing policy
- Do not use mocks, stubs, fakes, or monkey patching for core functionality tests.
- For bot basic functions, monitor checks, and preset rate queries, prefer real end-to-end or integration tests.
- Preset and on-chain query tests must use real RPC requests against configured live networks.
- If a real external dependency is unavailable, diagnose or skip with an explicit reason; do not replace it with a mock.

## Change policy
- Keep changes focused and minimal.
- Prefer fixing root causes over patching symptoms.
- When adding tests, cover real user-facing flows and preset behavior.
