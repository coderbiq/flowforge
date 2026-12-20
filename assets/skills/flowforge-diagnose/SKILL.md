---
name: flowforge-diagnose
description: Hypothesis-driven diagnosis loop for hard bugs and performance regressions. Reproduce, isolate, prove root cause, fix with regression test, and clean up.
---

# Diagnose Bugs & Regressions

1. **Redact secrets**: never paste tokens, passwords, or private keys into notes or logs.
2. **Build a fast feedback loop**: find the shortest deterministic command/test that exposes pass vs fail.
3. **Reproduce & minimize**: strip unrelated inputs until the failure reproduces reliably in one minimal case.
4. **Hypothesize**: list 2–3 ranked root-cause hypotheses with falsifiable predictions before editing code.
5. **Instrument & prove**: test the top hypothesis with targeted logs, assertions, or narrow probes; discard falsified ones immediately.
6. **Fix + regression test**: apply the smallest root-cause fix inside the owning module and add a regression test proving the failure cannot recur. If the fix alters an interface/seam, return to `flowforge-design`.
7. **Cleanup**: remove temporary probes/logs and re-run the full relevant test suite.
