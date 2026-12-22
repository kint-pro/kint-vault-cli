# Cast: secret-storage

Reviewer personas guarding this domain. Ids reference
`~/.claude/personas/roster.md`.

- **resilience-engineer** - the axis this domain exists on. Every defect here is
  an error that had nowhere to surface. Watches that each fix fails loudly, that
  nothing is written before everything is read, and that a partial result names
  what it did and did not do.
- **correctness-engineer** - value fidelity and name handling. What input breaks
  the storage path: a newline, a byte sequence that is not valid UTF-8, a value
  larger than a buffer, a name that collides only on some filesystems.
- **api-designer** - the contract these fixes change. `push` now fails where it
  used to succeed, an environment name can be refused, `edit` exits differently.
  Asks whether the new errors tell the caller what to do next, and whether the
  behavior is one a script can depend on.
