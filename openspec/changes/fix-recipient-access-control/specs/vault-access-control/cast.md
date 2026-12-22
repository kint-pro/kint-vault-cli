# Cast: vault-access-control

Reviewer personas guarding this domain. Ids reference
`~/.claude/personas/roster.md`.

- **security-auditor** - the axis this domain exists on. Who can read what, and
  can the record of that be trusted. Watches the MAC change, the recipient
  verification, the revocation guarantee, and whether a fix closes the reachable
  attack or only the theoretical one.
- **correctness-engineer** - the file discovery and the format version bump. The
  exclusion test is two lines in a function every command depends on; the version
  handling decides whether an old file is read, refused or misread. Asks what
  input breaks it.
- **resilience-engineer** - what happens when a fix fails halfway. Revocation
  that cannot complete, a command that finds nothing, a version it does not
  implement. Enforces that every one of those fails loudly and says what to do
  next.
