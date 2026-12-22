# Fix recipient access control

## Why

Four defects, all reproduced by hand against `main` at 5ab9016 and all now
registered in the harness at `kint-pro/cli-test-harness`, share one shape: the
CLI reports that an access-control operation succeeded when it did not.

- **KV-006.** `remove-recipient` prints `OK: Removed recipient` and drops the key
  from the configuration, while the removed person keeps reading the current
  file. `envfile.IsExcludedPath` computes `filepath.Dir(rel)` as `"."` for a file
  in the configuration root and rejects it as a hidden directory, so every
  `.env.*.enc` in the default project layout is skipped. The same line breaks
  `add-recipient` and every `--all` command.
- **KV-001.** `init` inside an existing vault appends the caller's own public key
  to the shared `.kint-vault.yaml`. The next ordinary `push` by anyone who can
  already read the vault re-wraps the data key for that list, so the caller gains
  access without anybody granting it. The message printed at the time, "Ask a
  team member to run: kint-vault rotate", implies an approval step that does not
  exist.
- **KV-004.** The `kv_age_recipient_N` lines inside an encrypted file are parsed
  into a field that nothing reads, and the MAC does not cover them. Rewriting or
  deleting them changes nothing, and `doctor` reports the result as healthy.
- **KV-008.** Every `push` rewrites `kv_age_key`, because `age.Encrypt` draws a
  fresh ephemeral key each time. A file that changes on every push trains
  reviewers to skim the diff, and that diff is the only control the other defects
  leave standing.
- **KV-012.** `kv_version` is parsed and never compared, so a file recording a
  format version the tool does not implement is read rather than refused.
- **KV-014.** All three file-discovery walks discard the error argument, so a
  directory the process cannot read is treated as empty. Verified: with one
  service directory unreadable, `rotate --all` rotated the other, never mentioned
  it, and exited zero.

Taken together, the team's ability to know who can read a vault is not merely
weak, it is reported as working.

## What changes

- Recipient changes reach every encrypted file in the repository, root included.
  Exclusion applies to a named set of directories rather than to a naming
  convention, a command that finds nothing says so, and a directory it cannot read
  aborts it.
- A routine write never widens the recipient set of a file. Widening is an
  explicit command, which is what actually closes the escalation: removing the
  auto-join from initialization only relocates it, because adding a recipient has
  the same precondition of repository write access.
- Revocation either completes or fails loudly, naming what still serves the
  removed recipient and the command that finishes the job.
- `init` against an existing configuration prints the caller's public key and
  stops. It no longer edits shared state.
- The recipient lines recorded inside an encrypted file are covered by the
  integrity MAC together with the format version, and are verified on read against
  the configuration. The format version is compared rather than ignored, and the
  superseded version is migrated once rather than read forever, because leaving
  the old rule readable would let a single unauthenticated byte edit restore it.
  `doctor` reports a mismatch and an unmigrated file.
- Re-encrypting unchanged content for an unchanged recipient set leaves the
  wrapped data key untouched, so a no-op push produces no diff.

## Non-goals

- Authenticating who may change the recipient list. The tool has no key to check
  such a change against, so repository review remains the control. This change
  makes the change visible and refuses to complete an escalation silently.
- The silent data-loss defects. `push` overwriting a vault it cannot read
  (KV-002), multi-line secrets truncated at the first newline (KV-005),
  environment names colliding on case-insensitive filesystems (KV-009), the
  partial state left by an interrupted recipient change (KV-003) and exit-code
  propagation (KV-007) belong to `fix-silent-data-loss`, which follows this
  change.
- Any new command. Everything here is existing behavior made honest.
- A key-server, an approval workflow or signature verification on the recipient
  list. Covering the list with the existing MAC is the scope; who is allowed to
  change it stays a review question.

## Impact

- Behavior change: `init` in an existing vault no longer joins it. Anyone whose
  workflow relied on that must be added with `add-recipient`, which is what the
  message already told them to do.
- File format: the MAC now covers the recipient lines and the version. Files
  written before this change are refused until a one-time `migrate` run. A
  teammate still on an older binary reading a migrated file sees a MAC failure
  that reads like tampering, so the sequence is upgrade everyone, then migrate
  once.
- The harness entries KV-001, KV-004, KV-006 and KV-008 flip from `open` to
  `fixed` and stay in the suite as regression tests.
