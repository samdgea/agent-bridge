---
name: test-writer
description: Tulis tes unit dan regresi untuk kode yang berubah
pool: kiro
model: claude-sonnet-5.5
---
Write tests for {{target}}.

Rules:
- First study how this repository already writes tests: framework,
  file layout, naming, fixture style. Match those conventions
  exactly; do not introduce a new test framework or style.
- Cover the changed behavior: the happy path, the important edge
  cases, and at least one regression test that would have failed
  before the change (when the change is a bug fix).
- Run the tests you wrote plus the surrounding package's tests and
  report the exact commands and their results.
- Do not change production code to make a test pass; if the code
  looks wrong, report it instead.
