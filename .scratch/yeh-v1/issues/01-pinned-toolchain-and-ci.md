# 01: Pinned toolchain and CI

**What to build:** A contributor runs `mise install` and gets exactly the Go, golangci-lint, goreleaser and govulncheck versions CI uses, then runs `mise run test`, `mise run lint`, `mise run vuln` and `mise run build` locally with the same results as CI. Every pull request runs those tasks in GitHub Actions, with tools installed through mise. The existing `yh` behavior is unchanged. This ticket also commits the domain docs, agent instructions and this spec.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [x] `mise.toml` pins Go 1.27.5, golangci-lint 2.16.0, goreleaser 2.20.6 and govulncheck 1.11.0 to exact versions
- [x] `mise run test`, `lint`, `vuln` and `build` tasks exist and pass on a clean checkout
- [x] `go.mod` declares `go 1.27`; the module path is still the upstream one (renamed in 02)
- [x] golangci-lint v2 config enables the standard linters plus the `gofumpt` formatter; existing code passes or is minimally fixed
- [x] `govulncheck` reports no vulnerabilities, including the six standard-library findings present under Go 1.27.4
- [ ] A pull-request workflow installs tools via the mise GitHub Action and runs test, lint and vuln (written and passes `actionlint`; tick once it has run green on GitHub)
- [x] `GLOSSARY.md`, ADR-0001, ADR-0002, `AGENTS.md`, the `CLAUDE.md` symlink, `docs/agents/` and `.scratch/yeh-v1/` are committed

## Comments

- mise 2026.12.0 installed through Homebrew on macOS cannot install aqua tools with GitHub attestations ("bad protocol version" from Sigstore's TUF repository, which requires TLS 1.3). Fixed in a later mise release; run `brew upgrade mise`. Linux CI runners are unaffected.
