## General rules

- Keep explanations short and technically accurate. Always respond in English unless explicitly requested otherwise.
- Always write the company name as `didcat` and project name as `gapi`. Preserve case-sensitive identifiers, paths and third-party names.
- Every commit will be reviewed by a human developer. Expect eyes on your work.
- Be conservative with delegation. Each spawned agent must have an exclusive task, defined goal and bounded scope.
- Expect the repository to be public. Keep secrets, credentials, personal data and machine-specific paths out of tracked files and logs.

## Planning and development

- Read `STATUS.md` before working. Explicit assignments take precedence over the general backlog.
- Treat `TODO.md` as the feature backlog. Resume unfinished implementation work from STATUS before selecting another feature unless assigned otherwise.
- Plan only the active feature, with concrete completion criteria and independently verifiable implementation slices. Record the dependency-ordered implementation and commit plan in STATUS.
- Inspect existing implementations before introducing new ones. Reuse existing systems and dependencies.
- Keep scope focused. Avoid speculative abstractions, unrelated refactors, dependency upgrades and infrastructure changes unless explicitly requested.
- TODO checkboxes are exclusively managed by human developers. Record implemented features awaiting human validation in STATUS instead of marking them complete or reimplementing them.
- Do not create additional trackers, roadmaps or release plans unpromptedly.
- Only items marked with the literal `- [?]` in `TODO.md` are current.

## Code style

- Write idiomatic, strictly typed Go. Use short, clear names and export only necessary APIs.
- Prefer constants, concrete types and explicit dependencies. Avoid unnecessary interfaces, mutable global state and implicit initialization.
- VERY IMPORTANT RULE: Keep code spacious. Separate declarations, guards, side effects and returns with blank lines.
- Do not add comments unless the logic is genuinely complex or non-obvious. Preserve required directives, licenses and API documentation.
- Keep functions and packages cohesive. Extract distinct responsibilities without arbitrary file-size rules.
- Handle errors explicitly and propagate caller contexts, cancellation and deadlines.
- Run `gofmt` on changed Go files.
- Fix the responsible layer rather than duplicating workarounds. Edit source files, not generated artifacts.

## Validation

- Keep implementation changes and focused regression tests together.
- Test successful behavior, rejection paths, boundary conditions and security invariants.
- Validate persistence-dependent guarantees against the actual database engine when applicable. Use isolated, disposable test environments.
- Never weaken tests or count skipped, unsupported or failed checks as successful validation.
- Validate every implementation slice and run the repository's final verification gate across the complete change series.
- Run the applicable Go checks:

  ```sh
  go test ./...
  go test -race ./...
  go vet ./...
  govulncheck ./...
  ```

- Automated validation does not replace human acceptance or security review.
- Keep tests focused and don't go on a spiral of creating thousands of very similar tests.

## Commits

- Always split-commit validated, independently reviewable changes. One feature is not automatically one commit.
- Separate behavior-preserving refactors, prerequisites, behavior changes and integration where appropriate. Never create broken intermediate commits.
- Aim for 100–300 changed lines per commit. More than 400 non-generated lines or eight files requires another split pass. Explain unavoidable exceptions in STATUS before committing.
- Stage explicit files or hunks. Inspect the staged diff and run `git diff --cached --check` before committing.
- Use short imperative subjects with a capitalized verb and no trailing period: `Add atomic session rotation`.
- Preserve unrelated staged and unstaged changes. Report blockers rather than overwriting user work.
- Never merge, cherry-pick, revert, amend or rewrite history without explicit authorization.
- Do not commit secrets, temporary files, local configuration or unintended build output.
- Do not bump versions, tag, push, publish or deploy without explicit authorization.

## Status and handoff

Maintain `STATUS.md` after every implementation slice and before ending a session. Keep it concise and sufficient to resume without access to the conversation.

Record:

- Active feature, completion criteria, plan and progress.
- Actual validation results and remaining checks.
- Known issues, blockers, security concerns and technical decisions.
- Features awaiting human validation.
- Next concrete implementation steps after human validation.

Replace superseded notes rather than accumulating a chronology. Maintain a single STATUS writer when delegating. Do not create STEP logs or clutter STATUS with completed work and commit references. We are using `git` for a reason.

Report individual commits, validation results and remaining blockers in the final handoff.

User-generated and existing documentation is holy. Never modify `TODO.md` or `AGENTS.md` without explicit authorization. Do not silently change documented contracts to accommodate implementation limitations.
