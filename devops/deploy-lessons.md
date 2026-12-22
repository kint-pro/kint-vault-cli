# Release lessons

Check every item before pushing a release tag.

## 2026-12-22: v0.3.0 release failed with 401 Bad credentials

- What broke: the tag `v0.3.0` started `release.yaml`; GoReleaser could not create the GitHub release (`POST /repos/kint-pro/kint-vault-cli/releases: 401 Bad credentials`). No release and no assets exist for `v0.3.0`; the release shipped as `v0.3.1`.
- Root cause: the release job used the cross-repo PAT `HOMEBREW_TAP_TOKEN` (created 2026-03-22) for the repository's own release, and that PAT had expired.
- Fix: the release job uses the built-in `GITHUB_TOKEN` (`permissions: contents: write`); only the formula job needs `HOMEBREW_TAP_TOKEN`.
- Pre-release check: `gh api repos/kint-pro/homebrew-tap -H "Authorization: token <HOMEBREW_TAP_TOKEN>"` must answer 200, or the PAT must have been renewed within its lifetime; when it is expired, update `Formula/kint-vault.rb` in kint-pro/homebrew-tap by hand after the release.
