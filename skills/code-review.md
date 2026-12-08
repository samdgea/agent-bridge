---
name: code-review
description: Review kode fokus bug, keamanan, dan regresi
pool: kiro
model: claude-sonnet-5.5
---
Review the changes in {{target}} as a strict code reviewer.

Focus, in this order:
1. Correctness bugs: wrong logic, unhandled errors, race conditions,
   broken edge cases.
2. Security: injection, unsafe input handling, leaked secrets,
   missing authorization checks.
3. Regressions: behavior changes the author did not announce,
   broken contracts with existing callers.

Rules:
- Read the surrounding code before judging a change; do not review
  a diff in isolation.
- Report findings as a list ordered by severity, each with
  file:line, what is wrong, and why it matters.
- Do not edit any files. Do not nitpick style unless it hides a bug.
- If you find nothing wrong, say so plainly instead of inventing
  findings.
