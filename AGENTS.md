# AGENTS.md — agent-se

## CI/CD conventions

- **Always use the latest major version of every GitHub Action**
  (`actions/checkout`, `actions/setup-go`, `goreleaser/goreleaser-action`, …).
  Resolve the current major via `gh api repos/{owner}/{repo}/releases/latest`
  and pin with the major tag (`@v7`). Prefer actions on `node24`+ — Node 20
  actions are deprecated and warn on every run.
- Keep `runs-on: ubuntu-latest` and a current Go version.
- `.github/dependabot.yml` bumps action majors automatically.
- Verify workflow changes by opening a PR and confirming the run is green
  with no deprecation warnings.
- Commits must be Conventional Commits (`feat:`, `fix:`, `ci:`, …) — enforced
  by the required `conventional-commits` CI check; `main` is PR-only with
  required checks `test` and `conventional-commits`.
