# Tasks

## 1. File discovery is explicit and never silently partial
- [x] 1.1 `envfile.IsExcludedPath`: exclude a named set (`.git`, `node_modules`, `__pycache__`, `.venv`, `venv`) matched on a segment strictly below the root; the root is not a segment and no other directory is inferred as excluded
- [x] 1.2 All three walks in `internal/commands/helpers.go` abort on a walk error naming the path, instead of returning nil
- [x] 1.3 Unit tests: a root-level file is found, a nested file is found, a file under `.git` and under `node_modules` is skipped, a file under `.config` is found, and an unreadable directory aborts
- [x] 1.4 Confirm the harness entries KV-006 and KV-014 pass

## 2. A search that finds nothing reports it
- [x] 2.0 `init` writes the encrypted file for the chosen environment immediately, holding no secrets, and every command drops its "the file does not exist yet" branch
- [x] 2.1 `add-recipient` and `remove-recipient` list every file they rewrote, and both exit non-zero naming the directory searched when they rewrote none; no command carries an exception
- [x] 2.2 The `--all` variants of pull, push, diff, rotate and validate do the same
- [x] 2.3 Update the harness expectation for a repository that legitimately has no encrypted file yet

## 3. Initialization stops, and a routine write never widens
- [x] 3.1 `CmdInit`: when a configuration exists and the caller is not among its recipients, print the public key and return without writing the configuration
- [x] 3.2 Replace the message implying a pending rotation with the exact command a maintainer runs
- [x] 3.3 `push`, `set`, `edit` and `delete` refuse when the configuration lists a recipient the existing file does not serve, naming those recipients and the command that adds them
- [x] 3.4 Confirm KV-001 passes, including the scenario where an ordinary write by an existing recipient grants nothing

## 4. Revocation is complete, loud, and always re-keys
- [x] 4.1 `CmdRemoveRecipient`: decrypt every target before writing any, so a failure to read aborts before the configuration changes
- [x] 4.2 On a write failure, name every file that still serves the removed recipient and the command that completes the revocation
- [x] 4.3 Revocation and rotation always generate a new data key; the carry-over from task 5 does not apply to them
- [x] 4.4 Command output and README state that history remains readable to the removed recipient and that changing the secret is the remedy
- [x] 4.5 Confirm the harness asserts the recovered data key bytes changed, not only that an identity stopped working

## 5. No-op writes produce no diff
- [x] 5.1 `writeFile` takes the target recipient set explicitly instead of calling `config.GetRecipients()`, so the write path never depends on when the configuration was saved
- [x] 5.2 Carry over the previous wrapped data key when the recipient set and the data key are both unchanged
- [x] 5.3 Confirm KV-008 passes and that adding a recipient still rewrites the wrapped key while unchanged values keep their nonces

## 6. The recorded recipient list is authenticated
- [x] 6.0 `backend.report()` keeps integrity failures distinct from a missing key, and no refusal names a command that would overwrite the evidence
- [x] 6.1 `computeMAC` covers the recipient entries as a sorted set together with the recorded version, length-prefixed like the existing fields
- [x] 6.2 On read, compare recorded entries against the configuration, and require the reader's own entry to open the file when it is listed; refuse a disagreement naming which set differs
- [x] 6.3 `kv_version` becomes `2` and is compared on every read; a higher version is refused naming it
- [x] 6.4 Version `1` is refused naming a one-time `migrate` command; `migrate` reads under the old rule and rewrites as version `2`; there is no path that applies the old rule to a version `2` file
- [x] 6.5 `doctor` reports a recipient disagreement and an unmigrated file, naming the repair command for each
- [x] 6.6 Confirm KV-004 and KV-012 pass and that the harness fixture for the superseded version is refused with the migration message

## 7. Close the loop
- [x] 7.1 Flip KV-001, KV-004, KV-006, KV-008, KV-012 and KV-014 to `fixed` in the harness registry with the commit that closes each
- [x] 7.2 Full harness run green, including the coverage floor
- [x] 7.3 README documents that initialization does not join a vault, the upgrade sequence for the format version, and the rollout hazard for teammates on an older binary

## 8. Review round: every refusal resolves, and no advice narrows a file
- [x] 8.1 `migrate` trusts the recorded recipients of a superseded file and rewrites it as the current version with the list it had; Decision 4 records why the earlier refusal was a deadlock
- [x] 8.2 `migrate` reports how many files it migrated before a failure stops it
- [x] 8.3 `rotate` refuses to drop a recipient a file records, naming `add-recipient` to keep it and `remove-recipient` to complete a revocation; every recipient-disagreement refusal names whichever of those succeeds from the caller's state
- [x] 8.4 `remove-recipient` completes a revocation for a key the configuration no longer lists but some file still records
- [x] 8.5 `add-recipient` and `remove-recipient` name the files they already rewrote as well as the ones they did not
- [x] 8.6 `init` creates the encrypted file when the configuration exists and the caller is a recipient, and refuses a directory holding encrypted files without a configuration
- [x] 8.7 `doctor` prints the checks it collected before exiting on a file walk it cannot complete
- [x] 8.8 `parseFile` refuses a line without a separator, a repeated key, an undefined `kv_` key, a repeated recipient index and non-contiguous indices, which is what the harness's independent parser already required
- [x] 8.9 `computeMAC` writes the size of each group before the group, so the boundary between secrets and recipients is inside the authenticated stream; mirrored in the harness
- [x] 8.10 The version gate lives in `vault.writeFile`, so no write path can reach a file without it; migration is the only mode that accepts the superseded version and a file that does not exist is still creatable
