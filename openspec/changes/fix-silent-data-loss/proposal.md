# Fix silent data loss in the vault

## Why

Six defects, reproduced by hand against `main` at 5ab9016 and registered in the
harness. Every one of them destroys or corrupts a secret, and every one reports
success while doing it.

- **KV-002.** `backend.EncryptFile` discards the error from decrypting the
  existing vault and falls through to a fresh data key. Anyone who can write the
  file overwrites the whole vault. Verified with a persona holding an unrelated
  age key, absent from the recipient list, who had never run any command in the
  repository: her `push` printed `OK: Encrypted 1 secrets` and exited zero, two
  of three secrets were gone, and the original recipient then read her content.
  The same path triggers for a teammate whose key file was regenerated or
  restored from the wrong backup.
- **KV-005.** Every update serializes the decrypted secret map back to `.env`
  text and immediately reparses it. `.env` cannot represent a newline, so a PEM
  private key stored with `set` comes back as its first line. TLS keys, SSH keys,
  service account JSON and certificate chains are precisely the multi-line
  secrets a team stores, and all of them are truncated on write.
- **KV-009.** `dev` and `DEV` are both valid environment names and map to
  different filenames, which macOS and Windows resolve to the same file.
  `push --env DEV` reports writing `.env.DEV.enc` and overwrites `.env.dev.enc`.
  On Linux the same command creates a second file, so identical commands produce
  different data on different machines.
- **KV-003.** `add-recipient` and `remove-recipient` save the configuration
  first, then rewrite files in a loop that calls `fatal()` on the first failure.
  With three services and one directory unwritable: the configuration lists the
  new recipient, two files serve them, one does not. Re-running the same command
  answers `ERROR: Recipient already exists` and exits, so the obvious recovery is
  a dead end.
- **KV-010.** `edit` passes `$EDITOR` to `exec.Command` as a bare executable
  name. The values developers actually have set carry flags, because a
  terminal-launched editor must be told to wait: `code --wait`, `subl -w`,
  `vim -f`, `emacsclient -c`. For all of them the editor never starts and the
  error reads `Edit failed (exit 1)`, blaming the editor.
- **KV-007.** `edit` reads the editor's exit code, prints it, and then exits 1
  regardless.

## What changes

- An existing encrypted file that cannot be decrypted aborts the command.
  Re-keying is what `rotate` is for, never a side effect of writing secrets.
- The path from decrypted secrets to encrypted file no longer passes through a
  lossy text format, so a value containing a newline survives a write.
- Environment names that differ only by case are refused, so the storage layout
  no longer depends on whether the filesystem is case sensitive.
- Recipient changes read everything before they write anything, and report
  precisely what was and was not changed when they cannot finish.
- `edit` starts an `$EDITOR` that carries arguments, distinguishes "the editor
  could not be started" from "the editor reported a failure", and exits with the
  editor's code.

## Non-goals

- The access-control defects. Joining a vault by editing the shared recipient
  list, unverified recipient entries, revocation that never reaches the root
  file, and wrapped-key churn belong to `fix-recipient-access-control`, which
  lands first.
- A general escaping scheme for `.env` files. The `.env` file the user edits
  keeps its existing rules; what changes is that the CLI stops using that format
  as its own internal channel.
- Migrating environment names that already collide. The change refuses only a new
  collision, leaves an existing pair readable, and reports it through the
  installation check so nobody discovers it through a command that stopped
  working.

## Depends on

- `fix-recipient-access-control`, because task 4 here touches the same recipient
  commands and should build on their corrected file discovery.

## Impact

- Behavior change: `push` now fails where it previously destroyed data. A user
  whose key is not in the recipient list gets an error instead of a rewritten
  vault.
- Behavior change: an environment name colliding by case with an existing one is
  refused.
- Secrets containing a newline become storable. Any secret previously truncated
  stays truncated; the tool cannot recover what was never written.
- Recovery for anyone already affected: a vault destroyed by KV-002 is very likely
  still in git history, so the last good ciphertext can be recovered from the
  commit before the destructive write, provided a recipient key from that time
  still exists. The README says so.
- Harness entries KV-002, KV-003, KV-005, KV-007, KV-009 and KV-010 flip from
  `open` to `fixed` and stay as regression tests.
