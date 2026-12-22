# Tasks

## 1. A vault that cannot be read is never overwritten
- [x] 1.1 `backend.EncryptFile`: distinguish absent, readable and unreadable; abort on unreadable naming the file, the cause and the rotate command
- [x] 1.2 Same treatment anywhere else an existing encrypted file is read before a write
- [x] 1.3 Confirm the harness scenario for KV-002 passes, including that the file is byte-identical after the refusal

## 2. Secrets no longer round trip through .env text
- [x] 2.1 Backend takes and returns `map[string]string`; remove the entry points that took or returned a formatted string
- [x] 2.2 `CmdSet`, `CmdDelete` and `CmdEdit` pass the map directly; `CmdGet` and `CmdList` consume the map directly instead of re-parsing formatted output
- [x] 2.3 `envfile.Parse` interprets escapes only inside a double quoted value and only the sequences `Format` emits; unquoted and single quoted values are literal; `envfile.Format` emits a double quoted escaped value only when the value needs it
- [x] 2.4 `pull` names any secret it still cannot represent rather than writing a value that reads back differently
- [x] 2.5 Unit tests for the parse and format pair over newline, tab, leading and trailing space, quotes, `#`, `=`, non-ASCII, a double quoted Windows path with backslashes, and a single quoted literal backslash-n
- [x] 2.6 Confirm KV-005 passes, including the scenario where an unrelated later write leaves a stored multi-line secret intact

## 3. Environment names cannot collide by case
- [x] 3.1 Selecting an environment refuses only when its own file does not exist and a differently-cased sibling does, naming both
- [x] 3.2 The scan aborts on a read error naming the path, and runs identically on case-sensitive and case-insensitive filesystems
- [x] 3.3 `doctor` reports an existing pair and names how to consolidate it
- [x] 3.4 Confirm KV-009 passes on macOS and is recorded as a reported skip on a case-sensitive filesystem

## 4. Recipient changes stage before they replace
- [x] 4.1 Decrypt every target before the first write; abort before touching anything if any cannot be read
- [x] 4.2 Write every new file to a staging path, then replace the existing files in a second pass, with a marker recording the operation while that pass is in flight
- [x] 4.3 The recipient set is passed explicitly into the write path, so the result does not depend on when the configuration was saved; verify no remaining write path calls `config.GetRecipients()`
- [x] 4.4 On failure, report every file that still serves the previous recipient set, every file that does not, and the command that completes the operation
- [x] 4.5 A later run that finds a marker reports the interrupted operation and names the completing command; `doctor` does the same
- [x] 4.6 Multi-file write commands stay sequential, with a note recording why
- [x] 4.7 Confirm KV-003 passes and that re-running the command is no longer a dead end

## 5. The editor is started as configured
- [x] 5.1 Split `$EDITOR` into a program and arguments; append the temporary file
- [x] 5.2 Report a failure to start the editor separately from a failure the editor reported, naming the configured value
- [x] 5.3 Exit with the editor's exit code when the editor ran
- [x] 5.4 Confirm KV-010 and KV-007 pass

## 6. Close the loop
- [x] 6.1 Flip KV-002, KV-003, KV-005, KV-007, KV-009 and KV-010 to `fixed` in the harness registry with the commit that closes each
- [x] 6.2 Full harness run green, including the coverage floor
- [x] 6.3 README documents that a value containing a newline is stored faithfully, how it appears in a pulled environment file, and the quoting rules that decide when escapes are interpreted
- [x] 6.4 README documents how to recover a vault destroyed before this change, from the commit preceding the destructive write
