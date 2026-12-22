# vault-access-control

## ADDED Requirements

### Requirement: Joining an existing vault never modifies shared state

The initialization command MUST print the caller's public key and stop when a vault
configuration already exists in that directory. It MUST NOT add the caller, or
anyone else, to the configured recipients, and MUST NOT modify any file that is
under version control.

#### Scenario: A second person initializes in an existing vault
- **Given** a vault whose configured recipients are alice only
- **When** bob runs the initialization command in that directory
- **Then** the command exits zero and prints bob's public key
- **And** the configuration still lists alice only
- **And** no file in the working tree has changed

#### Scenario: A routine write by an existing recipient grants nobody new access
- **Given** bob has run the initialization command in alice's vault
- **When** alice subsequently writes the vault in the ordinary way
- **Then** bob still cannot decrypt any secret

### Requirement: Recipient changes reach every encrypted file in the repository

Adding or removing a recipient MUST re-encrypt every encrypted environment file
in the repository, including files that sit directly in the directory holding the
configuration. Exclusion MUST apply to a documented, named set of directories
matched on a path segment strictly below the repository root, and MUST NOT be
inferred from a naming convention.

#### Scenario: The only encrypted file sits next to the configuration
- **Given** a repository whose single encrypted file is in the same directory as the configuration
- **When** a recipient is added
- **Then** that file is re-encrypted
- **And** the new recipient can decrypt it

#### Scenario: An encrypted file lives in a directory whose name begins with a dot
- **Given** an encrypted file inside a directory named `.config`, which is not in the excluded set
- **When** a recipient is added
- **Then** that file is re-encrypted like any other

#### Scenario: A repository mixes root-level and nested encrypted files
- **Given** encrypted files at the repository root and in two subdirectories
- **When** a recipient is added
- **Then** all three are re-encrypted
- **And** a command that operates on every file reports all three by path

### Requirement: A command that changed nothing says so

A command that searches for files to operate on and finds none MUST report that
it found none and MUST exit non-zero. It MUST NOT exit successfully in silence.

#### Scenario: No encrypted file matches the selected environment
- **Given** a repository with no encrypted file for the selected environment
- **When** a command that rewrites every such file runs
- **Then** it exits non-zero
- **And** the message names the environment and the directory it searched

#### Scenario: Adding the first colleague to a fresh vault
- **Given** a repository that has just been initialized and holds no secrets
- **When** a recipient is added
- **Then** the command succeeds, because initialization created the encrypted file
- **And** the rule that a command finding nothing exits non-zero needs no exception

### Requirement: Revocation removes access to the current secrets

Removing a recipient MUST leave every encrypted file in a state where the removed
key cannot decrypt it, and MUST rotate the data key so that a copy of the previous
wrapped key is useless. The command MUST NOT report success unless both hold for
every file it was responsible for.

#### Scenario: A departing team member is removed
- **Given** a vault whose configured recipients are alice and bob, with bob able to read every secret
- **When** alice removes bob
- **Then** bob cannot decrypt any encrypted file in the repository
- **And** the data key of every rewritten file differs from the one in use before

#### Scenario: Revocation cannot complete
- **Given** a repository in which one encrypted file cannot be written
- **When** a recipient is removed
- **Then** the command exits non-zero
- **And** the message names every file that still serves the removed recipient
- **And** the message names the command that completes the revocation

### Requirement: The recipient list recorded in an encrypted file is authenticated

The recipient entries stored inside an encrypted file MUST be covered by the
integrity MAC together with the recorded format version, as a sorted set. On read
they MUST be compared against the configured recipients, and the reader's own key,
when it appears among them, MUST actually open the file. A disagreement MUST be
refused with an error naming which set differs.

#### Scenario: A recipient entry is rewritten by someone who cannot decrypt
- **Given** a valid encrypted file whose recorded recipient entry has been replaced with an unrelated public key
- **When** any recipient reads the file
- **Then** the command exits non-zero naming the recipient mismatch
- **And** no plaintext is produced

#### Scenario: A recipient entry is deleted
- **Given** a valid encrypted file whose only recorded recipient entry has been removed
- **When** any recipient reads the file
- **Then** the command exits non-zero naming the recipient mismatch

#### Scenario: The installation check inspects the recorded recipients
- **Given** an encrypted file whose recorded recipients disagree with the configuration
- **When** the installation check runs
- **Then** it reports the file as failing and names the disagreement

#### Scenario: A reader listed among the recipients cannot open the file
- **Given** an encrypted file listing the reader among its recorded recipients
- **And** a wrapped data key that the reader's identity cannot open
- **When** the reader reads the file
- **Then** the command exits non-zero naming the disagreement rather than reporting a generic decryption failure

### Requirement: Writing unchanged content for an unchanged recipient set produces no change

Writing the vault MUST leave the encrypted file byte-identical, including the
wrapped data key, when the secrets, the data key and the recipient set are all
unchanged.

#### Scenario: The same content is written twice
- **Given** a populated vault and an unchanged input file
- **When** the vault is written twice in succession
- **Then** the second write leaves the encrypted file byte-identical to the first

#### Scenario: A recipient is added
- **Given** a populated vault
- **When** a recipient is added
- **Then** the wrapped data key changes
- **And** the encrypted value of every unchanged secret keeps its nonce

### Requirement: A directory that cannot be read stops the command

A command that searches the repository for files MUST abort when it cannot read a
directory, naming the path. It MUST NOT treat an unreadable directory as empty and
MUST NOT report success having skipped it.

#### Scenario: A service directory is unreadable
- **Given** a repository with two service directories, one of which the process cannot read
- **When** a command that rewrites every encrypted file runs
- **Then** it exits non-zero naming the unreadable directory
- **And** it does not report the other directory as the complete result

### Requirement: A routine write never widens who can read a file

A command that writes secrets MUST refuse when the configuration lists a recipient
that the existing encrypted file does not already serve. The refusal MUST name the
recipients that would have been added and the command that adds them deliberately.

#### Scenario: The configuration lists someone the file does not serve
- **Given** an encrypted file encrypted to alice only
- **And** a configuration listing alice and bob
- **When** alice writes secrets in the ordinary way
- **Then** the command exits non-zero naming bob
- **And** the encrypted file is unchanged
- **And** bob still cannot decrypt it

#### Scenario: The recipient is added deliberately
- **Given** the same repository
- **When** alice runs the command that adds a recipient
- **Then** the file is re-encrypted and bob can decrypt it

#### Scenario: A write that does not widen proceeds
- **Given** an encrypted file whose recipients equal the configured recipients
- **When** secrets are written
- **Then** the command proceeds normally

### Requirement: A format version the tool does not implement is refused

Reading an encrypted file MUST compare its recorded format version against the
version the tool implements, MUST refuse a higher version naming it, and MUST
refuse a version written under a superseded integrity rule, naming the one-time
command that migrates it. The tool MUST NOT read a superseded version silently.

#### Scenario: A file from a future version
- **Given** an encrypted file recording a format version higher than the tool implements
- **When** a recipient reads it
- **Then** the command exits non-zero naming the unsupported version
- **And** no output file is written

#### Scenario: A file from the superseded version
- **Given** an encrypted file recording the previous format version
- **When** a recipient reads it
- **Then** the command exits non-zero naming the migration command

#### Scenario: A downgraded version field is not a way back
- **Given** a current-version file whose recorded version has been edited to the previous one
- **When** a recipient reads it
- **Then** the command exits non-zero
- **And** the previous integrity rule is not applied to it

### Requirement: Revocation and rotation always generate a new data key

Removing a recipient and rotating MUST generate a new data key rather than
re-wrapping the existing one for a smaller set. The carry-over that keeps an
unchanged file byte-identical MUST NOT apply to either command.

#### Scenario: A recipient is removed
- **Given** a populated vault with two recipients
- **When** one is removed
- **Then** the data key recovered from the rewritten file differs from the one recovered before

#### Scenario: An ordinary write still carries the key over
- **Given** a populated vault whose recipients are unchanged
- **When** the same content is written again
- **Then** the data key and the wrapped key are unchanged

### Requirement: Revocation does not reach material already committed

The documentation and the command output MUST state that a removed recipient
keeps the ability to decrypt versions of the file that already exist in version
control, and MUST direct the reader to change the affected secret when that
matters.

#### Scenario: A recipient is removed from a repository with history
- **Given** a repository whose history contains the encrypted file from before the removal
- **When** a recipient is removed
- **Then** the removed recipient can still decrypt the historical version
- **And** the output states this and names changing the secret as the remedy

### Requirement: The installation check reports states a failed command left behind

The installation check MUST detect and name an encrypted file whose recorded
recipients disagree with the configuration, and an encrypted file recording a
superseded format version, and MUST name the command that repairs each.

#### Scenario: A recipient change was interrupted
- **Given** a repository where one encrypted file serves a different recipient set than the configuration
- **When** the installation check runs
- **Then** it reports that file as failing, naming the disagreement and the repair command

#### Scenario: A file was never migrated
- **Given** a repository containing an encrypted file recording the superseded format version
- **When** the installation check runs
- **Then** it reports that file and names the migration command

### Requirement: Initialization creates the encrypted file

Initializing a vault MUST write the encrypted file for the chosen environment
immediately, holding no secrets, so that every later command operates on a file
that exists.

#### Scenario: A vault is initialized
- **Given** an empty repository
- **When** the vault is initialized for an environment
- **Then** the encrypted file for that environment exists and records the configured recipients
- **And** reading it yields no secrets rather than an error about a missing file

### Requirement: A refusal names a command that resolves it

Every refusal that blocks a write MUST name a command that succeeds from the state
the user is in. A refusal MUST NOT name a command that fails for the same reason
the refusal was raised.

#### Scenario: A write is refused because the file does not serve a configured recipient
- **Given** a configuration listing a recipient the encrypted file does not serve
- **When** a write is attempted
- **Then** the refusal names the command that re-keys every file to the configured recipients
- **And** running that command leaves the write succeeding

### Requirement: Migration converts the format without arbitrating the recipient list

Migrating a file that records a superseded format version MUST verify it under the
superseded integrity rule and rewrite it as the current version carrying the recipient
list the file already records. It MUST NOT refuse because that list disagrees with the
configuration, and MUST NOT change the list. A run that cannot read one file MUST report
how many files it migrated before it stopped.

#### Scenario: A superseded file records recipients the configuration does not list
- **Given** a file recording the superseded format version whose recipients differ from the configuration
- **When** the migration command runs
- **Then** the file records the current format version and the recipient list it already had
- **And** the command that re-keys every file to the configured recipients succeeds afterwards
- **And** no state remains in which each of the two commands names the other

#### Scenario: One file in a migration run cannot be read
- **Given** two files recording the superseded version, one of which fails its integrity check
- **When** the migration command runs
- **Then** it exits non-zero
- **And** it reports how many of the files it migrated before it stopped

### Requirement: No command narrows a file's recipient set as a side effect

A command MUST refuse to re-key an encrypted file to a recipient set that drops a
recipient the file currently records, unless the caller named that recipient. The
refusal MUST name the command that keeps the recipient and the command that removes it
deliberately. Completing an interrupted revocation MUST be possible with the command
that removes a recipient, even when the configuration no longer lists that recipient.

#### Scenario: A recipient change failed part way and a re-key would undo it
- **Given** a repository where one file serves a recipient the configuration does not list
- **When** the command that re-keys every file to the configured recipients runs
- **Then** it exits non-zero naming that recipient
- **And** the refusal names both the command that keeps the recipient and the command that removes it
- **And** the file still serves that recipient

#### Scenario: The interrupted grant is finished
- **Given** the same repository
- **When** the recipient is added again
- **Then** every encrypted file serves that recipient and the configuration lists him

#### Scenario: The interrupted revocation is finished
- **Given** a repository where the configuration no longer lists a recipient that some encrypted file still records
- **When** that recipient is removed again
- **Then** the command completes the revocation rather than reporting that the recipient does not exist

### Requirement: Initialization refuses a repository whose configuration is missing

Initializing MUST refuse when the directory holds encrypted files but no configuration,
naming the files and what the operator must do to recover the configuration. When the
configuration exists and the caller is already a recipient, initialization MUST create
the encrypted file for the configured environment if it is absent, so that reporting the
vault as initialized is true.

#### Scenario: Encrypted files without a configuration
- **Given** a directory holding an encrypted file and no configuration
- **When** the vault is initialized there
- **Then** the command exits non-zero naming the encrypted file
- **And** no configuration is written

#### Scenario: An initialized vault whose encrypted file went missing
- **Given** a configuration listing the caller as a recipient and no encrypted file for its environment
- **When** the vault is initialized again
- **Then** the encrypted file exists and holds no secrets
- **And** the command reports the vault as already initialized

### Requirement: The recorded file is refused when its structure is ambiguous

Reading an encrypted file MUST refuse a line that carries no separator, a repeated
secret key, a metadata key under the reserved prefix that the format does not define,
a repeated recipient index and recipient indices that are not contiguous from zero. It
MUST NOT silently drop such a line or resolve it by taking whichever occurrence came
last.

#### Scenario: A secret line is duplicated
- **Given** an encrypted file in which one secret line appears twice
- **When** a recipient reads it
- **Then** the command exits non-zero
- **And** no plaintext is produced

#### Scenario: A metadata key the format does not define
- **Given** an encrypted file carrying a line whose key uses the reserved prefix and is not defined
- **When** a recipient reads it
- **Then** the command exits non-zero

### Requirement: The integrity value covers the boundaries between its groups

The integrity value MUST authenticate where the secrets end and the recipients begin,
so that no two different groupings of the same fields produce the same value.

#### Scenario: A key and value moved into the recipient list
- **Given** a set of secrets and recipients
- **When** the same fields are regrouped so that a secret key and value become recipient entries
- **Then** the two integrity values differ

### Requirement: The format version is checked by the write path itself

Every write of an encrypted file MUST check the version recorded by the file it
replaces, so that no caller can reach a write without the check. A file that does not
exist yet MUST remain writable, and migration MUST be the only write accepting a file
that records the superseded version.

#### Scenario: A write reaches a superseded file without going through a read
- **Given** a file recording the superseded format version
- **When** any write path other than migration targets it
- **Then** the write is refused naming the migration command
- **And** the file is left byte-identical

### Requirement: An integrity failure is not reported as a wrong key

A failure of the integrity check MUST be reported as a distinct error naming
integrity, and MUST NOT be reported as the caller's key being absent from the
recipients.

#### Scenario: The integrity value does not verify
- **Given** an encrypted file whose integrity value has been altered
- **When** a recipient reads it
- **Then** the error names the integrity failure
- **And** it does not suggest a command that would overwrite the file
