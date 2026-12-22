# Design: silent data loss

## Context

Every defect in this change is the same failure of nerve: an error occurred, and
the code chose to keep going. The project's own rules say fail fast, no silent
fallbacks, no default values when logic fails. These six places do the opposite,
and the cost is destroyed secrets.

## Decision 1: a failed decryption of an existing file stops the command

```go
if existing, err := vault.DecryptForUpdate(enc); err == nil && existing != nil {
    return vault.WriteEncryptedFileWithKey(enc, secrets, existing.DataKey, existing.Cipher)
}
return vault.WriteEncryptedFile(enc, secrets)
```

The `err == nil` reads as a reasonable guard and is in fact a data destroyer. The
three outcomes are conflated into two:

- the file does not exist, so a fresh data key is correct;
- the file exists and decrypts, so its data key and nonces are carried over;
- the file exists and does not decrypt, which is not a case to fall through, it
  is a case to stop.

The third gets the first's treatment. Splitting them is the whole fix, and the
error message matters as much as the split: the caller needs to know that the
file exists, that their key cannot open it, and that `rotate` is the deliberate
way to replace it.

This is the only change in the set that makes a previously succeeding command
fail. That is the point.

## Decision 2: the internal path stops going through .env text

```
secrets -> envfile.Format(...) -> EncryptContent(cfg, content) -> envfile.Parse(content) -> secrets
```

A `map[string]string` is serialized to a line-oriented format with no escaping and
immediately parsed back, inside one process, because the encryption entry point
happened to take a string. Along the way `Parse` truncates at the first newline,
trims whitespace and strips a matching pair of surrounding quotes, so the round
trip is lossy three separate ways.

The backend gets entry points that take the map. `CmdSet`, `CmdDelete` and
`CmdEdit` stop calling `Format` on data they are about to re-parse. Review found
the same pattern on the read side, which the first draft missed entirely:
`backend.Decrypt` returns `envfile.Format(secrets)` and `CmdGet` and `CmdList`
immediately `Parse` it again, so a multi-line secret stored correctly under a
fixed write path would still come back truncated. `Decrypt` returns a map too, and
`Format` is reserved for the one place that writes a real file.

### What the file format has to say about a newline

`pull` writes an actual `.env` file, and a newline cannot live in an unquoted
value. The first draft said `Format` escapes and `Parse` unescapes what `Format`
escaped, which review correctly called unresolvable as stated: `Parse` also reads
files humans wrote, and a human writing `KEY="C:\Users\name"` has no way to
signal that the backslash is literal.

The rule is therefore pinned to the value's quoting, which is the convention
dotenv readers already use:

- An unquoted value is taken literally. No escape sequence is interpreted. This is
  what a hand-written file gets by default.
- A single-quoted value is taken literally with the quotes removed. Nothing inside
  is interpreted, which gives a human an explicit way to write a backslash.
- A double-quoted value has `\n`, `\r`, `\t`, `\\` and `\"` interpreted, and
  nothing else. An unrecognized sequence such as `\U` stays literal.
- `Format` emits a double-quoted, escaped value when and only when the value
  contains a character it could not otherwise round trip, and an unquoted value
  otherwise.

That makes `Format` output re-readable by `Parse`, keeps hand-written files
working, and gives a person a documented way to express both intents. A value that
still cannot be represented, which after this rule means none, would be named
rather than written silently.

## Decision 3: environment names may not collide by case

`ValidateEnvName` accepts `[a-zA-Z0-9_-]+` and `EncFile` puts the name straight
into `.env.<env>.enc`. On a case-insensitive filesystem two names designate one
file, and `push --env DEV` reports writing `.env.DEV.enc` while overwriting
`.env.dev.enc`.

Normalizing every name to lower case was weighed and rejected: it silently
rewrites what the user typed and merges two environments that are genuinely
separate on Linux. Refusing the collision keeps the name and makes the conflict
visible, and behaves the same on every platform, which is the property that was
missing.

Two corrections from review, both of which would otherwise have reproduced the
defect the decision exists to close:

- The refusal applies only when the selected file does not already exist and a
  differently-cased sibling does. Without that scope, a repository that already
  holds both `.env.dev.enc` and `.env.DEV.enc` from a Linux-only team would find
  every command refusing both names the moment the tool is upgraded, locking the
  vault rather than protecting it.
- The scan cannot inherit the swallowed walk errors of KV-014. A permission error
  during the scan aborts the command naming the path. A scan that answers "no
  collision" because it could not look is exactly the silent failure being fixed.

An existing collision is reported by `doctor` with instructions to consolidate,
so a team that has one learns about it from a diagnostic rather than from a
command that stops working.

## Decision 4: stage every file, then rename them together

The recipient commands write the configuration, then loop over files calling
`fatal()` on the first failure.

The first draft reordered this to read everything, write the files, then write the
configuration, and asserted that real atomicity needed a mechanism the tool does
not have. Review rejected both halves, and both rejections were right.

The reordering is actively wrong. `vault.writeFile` obtains its recipient list
from `config.GetRecipients()`, which reloads `.kint-vault.yaml` from disk, and
`backend.ReEncrypt` ignores the config it is handed and calls
`vault.ReEncryptFile`, which reaches the same disk read. Writing the configuration
last therefore re-encrypts every file for the *old* recipient set: the added
recipient still cannot read anything, the removed one is not cut off, and the
command reports success. That is KV-001 and KV-006 rebuilt by the fix meant to
prevent them.

So the write path stops reading global state. `writeFile` takes the target
recipient set as a parameter, which is task 5.1 of the access-control change, and
after that the ordering of the configuration write is a choice rather than a
hidden dependency.

The atomicity claim was also too quick. `config.AtomicWrite` already does temp
file plus rename, and the cross-file version is built from the same primitive:
write every new file to a staging path, then rename them all in a second pass, and
leave a marker naming the operation while the pass is in flight. Renames within a
directory are cheap and do not fail for the reasons writes do, so the window
between the first and last rename is orders of magnitude smaller than the window
between the first and last encryption. It is not a transaction, and the marker is
what covers the remainder: a run that finds a marker reports the interrupted
operation and names the command that completes it, rather than leaving the user to
notice.

`doctor` reports the same state, because the user who most needs to know is the
one who never saw the original error.

## Decision 5: $EDITOR is a command line, not a filename

`exec.Command(editor, tmpPath)` treats the whole variable as an executable name.
Real values carry flags, because a GUI editor launched from a terminal has to be
told to wait: `code --wait`, `subl -w`, `mate -w`, `vim -f`, `emacsclient -c`.
For every one of those the lookup fails, the error is not an `*exec.ExitError`,
and the code falls to its default of 1 and prints `Edit failed (exit 1)`. The
editor never ran and the message blames it.

Splitting on whitespace covers every value above and matches what other tools
that honor `$EDITOR` do. A path containing a space breaks under that rule, which
is the known trade the convention already carries; the fix for such a path is a
wrapper script, and the error message says so. What must not survive is the
current behavior, where a failure to start and a failure reported by the editor
are the same message.

The exit code follows from the same split: when the editor ran and failed, exit
with its code instead of 1.

## Decision 6: the multi-file write paths stay sequential

`internal/commands/parallel.go` already runs `--all` work across goroutines, today
only for the read-only commands. Nothing stopped a future change from applying it
to the recipient loops, which would reintroduce the partial-failure problem with
no specification of which goroutines succeeded.

The write paths are pinned sequential, and the reason is written down rather than
left as an accident of who wrote which loop. If that ever needs to change, the
staging and rename pass of Decision 4 is what makes it safe, and the partial
failure semantics have to be specified first.

## Ordering

Decision 1 first and alone. It is small, it is the most severe defect in the
repository, and every later scenario is easier to trust once writing cannot
destroy a vault. Then Decision 2, which touches the most call sites. Then 3, 4
and 5, which are independent of each other.

## Alternatives considered

- **Keeping the `.env` round trip and escaping newlines inside it.** Rejected.
  It preserves an internal serialization that exists only by accident, and it
  leaves the trimming and quote-stripping losses in place.
- **Normalizing environment names to lower case.** Rejected, see Decision 3.
- **Parsing `$EDITOR` with full shell semantics.** Rejected: it would mean either
  a shell dependency or a quoting implementation, for a variable whose real-world
  values are a program and some flags.
