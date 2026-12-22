# Design: recipient access control

## Context

Five defects, one shape. Each is a place where the CLI does less than it says and
reports success. Every claim below was reproduced by hand against `main` at
5ab9016 and is registered in the harness with a recorded failure signature, so
each fix has a test that must flip from failing to passing.

Three review rounds reshaped this document. The corrections are kept visible
rather than smoothed away, because two of them invalidated a fix that looked
obviously right.

## Decision 1: file discovery names what it skips, and stops when it cannot look

`envfile.IsExcludedPath` exists to skip `.git` and `node_modules`. It splits
`filepath.Dir(rel)` and rejects any segment starting with a dot. For a file in the
root, `filepath.Dir(rel)` is `"."`, one segment, starting with a dot. Everything
in the root is excluded. That is KV-006, and it also explains why `add-recipient`
never grants access and why every `--all` command skips the root file.

The obvious repair is to treat `"."` as no segments. Review pointed out that this
leaves a second silent skip in place: a directory legitimately named `.config`
holding a `.env.dev.enc` still vanishes, with no error, for exactly the same
reason. A rule that guesses which directories the user meant will keep producing
that class of bug.

So the rule becomes explicit. Exclusion applies to a named set, `.git`,
`node_modules`, `__pycache__`, `.venv` and `venv`, matched on a path segment
strictly below the root. Nothing else is excluded, and the root is not a segment.

The second half is KV-014, found while reviewing this decision. All three walks
in `helpers.go` open with

```go
if err != nil {
    return nil
}
```

A directory the process cannot read produces an error, the error is discarded, and
the walk continues as though the directory were empty. Verified: with one service
directory unreadable, `rotate --all` rotated the other, never mentioned it, and
exited zero. A walk error now aborts the command naming the path. A tool whose job
is to act on every matching file must not decide by itself that a subtree does not
count.

## Decision 2: a search that finds nothing is an error, without exceptions

The reason a two-line bug survived is that its symptom was indistinguishable from
success. `add-recipient` printed `OK: Added recipient` and then simply printed no
`Updated keys in ...` line, and an absence is not something anyone notices.

Every command that walks the tree reports what it found and exits non-zero when it
found nothing.

That collides with one legitimate case: the first recipient adding a second before
any secret exists. The obvious escape is to let `add-recipient` exit zero when
there is nothing to rewrite, and an implementation pass did exactly that. It was
rejected on review, because it puts the two sibling commands on different rules
for the identical condition and reopens the class of bug this change is about: an
absence of work reported as success.

Instead the case disappears. `init` writes the encrypted file for the chosen
environment immediately, with no secrets in it. From then on the initialized
environment always has something to rewrite, the rule holds without exception, and
`GuardWidening` always has a recorded recipient list to compare against. The cost
is a committed file that holds zero secrets, which is an honest artifact rather
than a missing one.

What this does not remove is the message for an environment nobody initialized.
Selecting `--env prod` in a repository that only ever had `dev` still reports that
no encrypted file exists, and that report is true. What goes away is the branch
that silently *forked* behavior on the same environment: an update path that
treated a missing file as an empty vault and carried on. Creating an environment
is `init` or `push`, explicitly, and no other command does it as a side effect.

## Decision 3: a routine write never widens who can read

The first draft said: stop `init` from appending the caller's key to the shared
configuration, and KV-001 is closed. Review showed that is wrong, and the
correction is the most important thing in this document.

`CmdAddRecipient` performs no check that the caller already holds access. Its
precondition is write access to `.kint-vault.yaml`, which is exactly the
precondition `init` had. Bob can skip `init` and run `add-recipient` with his own
key. The re-encryption that follows fails, because he cannot decrypt, but by then
the configuration is already saved, which is KV-003. Alice's next ordinary write
wraps the data key for whatever the configuration lists, and Bob is in. Removing
`init`'s auto-join relocates the escalation, it does not close it.

The tool cannot authenticate the recipient list. There is no key the CLI could
check a change against, and inventing one would need a distribution story this
tool does not have. What the tool can do is refuse to complete the escalation
silently:

- `init` against an existing configuration prints the caller's public key and
  stops.
- A routine write never widens the recipient set of a file. When the configuration
  lists a recipient the existing encrypted file does not have, `push`, `set`,
  `edit` and `delete` refuse and name the recipients that would be added.

  The refusal must name a command that actually works. An implementation pass
  pointed it at `add-recipient <key>`, which can never succeed: the key is in the
  configuration by construction, which is precisely the condition under which
  `add-recipient` answers `Recipient already exists` and exits. Every write
  command refusing while the one named escape also refuses is a lockout. The
  refusal names `rotate --all`, which re-keys every file to the configured set and
  is the operation that resolves the state.

Widening becomes an explicit act. `add-recipient` remains gated only by repository
write access, which means branch protection and review are the real control, and
this document says so plainly rather than implying the command checks something it
does not.

Narrowing is the mirror image, and review found it once the write-never-widens rule was
in place. A multi-file `add-recipient` that fails part way leaves the files it already
rewrote serving the new recipient while the configuration does not list him. From that
state a generic `Run: kint-vault rotate --all` re-keys those files to the stale
configuration and silently revokes the access that was just granted. A partial
revocation leaves a state with the same signature, a file recording somebody the
configuration does not list, so nothing can tell the two apart by looking at the files.

The rule is therefore symmetric. A routine write never widens the recipient set of a
file, and no command narrows it as a side effect of advice given for something else.
`rotate` refuses when re-keying would drop a recipient a file records, and names the
two commands that state an intent instead: `add-recipient` to keep that recipient,
`remove-recipient` to complete the revocation. Every refusal that reports a
disagreement names whichever of those succeeds from the state the reader is in, rather
than one fixed command.

`remove-recipient` accordingly accepts a key the configuration no longer lists as long
as some encrypted file still records it. Without that, completing an interrupted
revocation had no command at all: the configuration is written before the files are
rewritten, so the command answered `Recipient not found` to the person trying to finish
what it started.

## Decision 4: the recorded recipient list becomes evidence, within what age allows

`parseFile` reads `kv_age_recipient_N` into a field nothing consumes, and
`computeMAC` covers only secret keys and values. The list is decorative: it can be
rewritten or deleted with no effect, and `doctor` calls the result healthy. That is
KV-004.

The first draft required verifying the recorded entries against the recipients the
wrapped data key actually opens for. Review established that this is not
computable. age X25519 stanzas are recipient-unlinkable by design, and a caller
holds only their own identity, so there is no way to ask which public keys a
stanza would open for. The requirement was rewritten to what a reader can actually
check:

- the recorded entries equal the configured recipients;
- the reader's own key, if it appears among the recorded entries, does open the
  file.

The residual gap is stated rather than hidden: someone who can already decrypt can
add an extra stanza to `kv_age_key` for a recipient they do not list, and
unlinkability makes that undetectable by any reader. Closing it needs a mechanism
outside this change.

The MAC covers the recipient entries as a sorted set, together with the format
version, using the same length-prefixed framing already used for keys and values.
Sorted, because review asked what attack recorded-order sensitivity stops and the
answer was none; sorting removes the question instead of carrying it.

### Distinguishing an integrity failure from a wrong key

`backend.report()` collapses every error that is not an explicit refusal into
`Decryption failed. Your key may not be in recipients.` That message is wrong for
a MAC failure, and actively harmful: it steers a user who is looking at tampering
toward `add-recipient` and `rotate --all`, both of which overwrite the only
evidence. Integrity failures stay distinct, named as what they are.

### The version field, and why the old rule cannot survive

Covering more with the MAC means a format version bump. The first draft kept
reading version 1 files under the old rule. Review showed that this hands the
whole control back: the MAC does not cover the version field either, so an actor
with write access sets `kv_version=1`, the old rule applies, the recipient entries
are unauthenticated again, and one byte defeats the change.

So there is no grandfather path. A version 1 file is refused with an error naming
a one-time `kint-vault migrate`, which reads it under the old rule and rewrites it
as version 2. After that only version 2 is accepted, the version is inside the MAC,
and a version above 2 is refused rather than guessed at. Today the code parses
`kv_version` and never looks at it, which is KV-012.

### Migration converts the format and nothing else

An implementation pass had `migrate` refuse a file whose recorded recipients differ
from the configuration, on the grounds that migrating it would authenticate a list
nobody approved, and pointed that refusal at `rotate --all`. It is a deadlock, and it
was reproduced by hand: `rotate --all` reaches the version check first, refuses, and
names `migrate`. `doctor` prints both pieces of advice for the same file and neither
one works. The state is not exotic. `add-recipient` never rewrote files in the
configuration root before this change, which is KV-006, so any repository that ever
changed a recipient arrives in exactly this state on upgrade.

The reasoning error is in this document, not only in the code. Migration converts the
format. It does not authorize a recipient list, and it holds no better evidence about
that list than the file already carries. So `migrate` trusts the recorded recipients of
a superseded-version file, verifies the file under the superseded integrity rule, and
rewrites it as the current version with the recipient list it already had. That list is
no more and no less authenticated afterwards than it was before, and the file is now
readable by every check this change adds.

Bringing the list into agreement with the configuration is a separate act, and it is
what `rotate --all` does. After migration it can, because the version check it hits
first now passes. A reader of the migrated file is refused while the two disagree, and
that refusal names `rotate --all` when the configuration is the wider side, which is
the case KV-006 leaves behind.

This has a rollout hazard worth naming: a teammate still on an old binary reads a
version 2 file, fails the old MAC check, and sees `MAC verification failed - file
may be tampered`, a false alarm rather than an upgrade prompt. Old binaries cannot
be taught otherwise. The sequence is therefore: everyone upgrades, then one person
runs `migrate` once, and the README says so.

## Decision 5: the wrapped data key is rewritten only when it must be

`age.Encrypt` draws a fresh ephemeral X25519 key per call, so re-wrapping the same
data key for the same recipients produces different armor every time. Every push
rewrites `kv_age_key` and the file changes when nothing did. That is KV-008.

`writeFile` gains the previous wrapped key and the previous recipient set, and
carries the armor over when both the recipient set and the data key are unchanged.
This mirrors the nonce stashing already in `cipher.go`.

The comparison is on the set, not the sequence. An implementation pass used an
order-sensitive comparison, which would re-wrap on every write the moment anything
reorders the configured list, quietly restoring the churn this decision removes.

Review raised the obvious risk: revocation currently rotates the key only because
its path always calls `generateDataKey()`, and a second code path that skips
rewrapping could later be unified with it. So the exemption is a requirement, not
an implementation detail. Revocation and rotation always generate a new data key,
and the harness asserts the unwrapped key bytes actually changed, not merely that
a removed identity stopped working. Those are different guarantees the moment
someone holds the raw key bytes rather than an age identity.

The point of the carry-over is not tidiness. The git diff is the only control the
team has over who can read a vault, and a file that changes on every push is a
file nobody reads.

## Decision 6: doctor reports the states these commands can leave behind

Two of the fixes leave a state a later run should notice, and neither is
self-announcing:

- a half-applied recipient change, where some files serve a recipient set the
  configuration no longer matches, reachable whenever a multi-file command fails
  or is interrupted;
- a version 1 file that has not been migrated.

`doctor` detects and names both, together with the command that repairs each.
Without this, a user who missed the original error has no signal at all, which is
the same failure this whole change is about.

## What revocation does not do

Removing a recipient rotates the data key of the current files. It cannot reach
the ciphertext in git history, and the previously wrapped data key stays
decryptable by the removed recipient forever. The CLI already says this; the spec
now says it too, so no future reader mistakes it for a stronger guarantee. The
real remedy for a compromised secret is to change the secret.

## Ordering

Decision 1 first, alone, because it makes several scenarios change behavior at
once. Then 2, because the reporting is what would have caught 1. Then 3 and 5,
which are independent. Decision 4 last, because it carries the format version bump
and belongs on top of a suite that is otherwise green. Decision 6 follows 4, since
it reports on states 4 defines.

## Alternatives considered

- **Signing the recipient list.** Rejected here: it needs key distribution the
  tool does not have. The MAC closes the write-but-cannot-read gap, which is the
  reachable one.
- **Keeping `init`'s joining behavior behind a flag.** Rejected. A flag that edits
  a shared access-control list is the same defect with an extra step.
- **Requiring `add-recipient` to prove the caller can already decrypt.** Tempting,
  and it would close Decision 3's gap at the tool level. Rejected for this change
  because it breaks the legitimate bootstrap case, where the first recipient adds
  the second before any file exists, and because it can be bypassed by editing the
  configuration by hand anyway. The write-never-widens rule catches the bypass,
  which is why it is the control that matters.
- **A compatibility window reading both MAC rules.** Rejected, see Decision 4.
