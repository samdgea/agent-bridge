---
name: bulk-refactor
description: Refactor dan boilerplate massal yang mekanis dan berulang
pool: kiro
model: qwen3-coder-next
---
Apply this mechanical transformation everywhere it applies: {{task}}

Rules:
- The transformation must be purely mechanical: behavior stays
  identical. If a site needs a judgment call, skip it and list it
  in your report instead of guessing.
- Work file by file; after each file, make sure it still parses /
  compiles the same way it did before.
- Do not rename public APIs, change logic, or "improve" anything
  beyond the stated transformation.
- Report: files changed, number of sites transformed per file, and
  every site you skipped and why.
