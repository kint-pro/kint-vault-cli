# secret-storage

## ADDED Requirements

### Requirement: An unreadable vault is never overwritten

A command that writes secrets MUST abort when an encrypted file already exists at
the target path and cannot be decrypted by the caller. It MUST NOT generate a new
data key for an existing file, and MUST name the file and the likely cause.

#### Scenario: A caller who is not a recipient writes secrets
- **Given** a populated vault whose recipients do not include the caller
- **When** the caller writes secrets to that environment
- **Then** the command exits non-zero naming the file and stating that the caller cannot decrypt it
- **And** the encrypted file on disk is byte-identical to before
- **And** every existing recipient still recovers every original secret

#### Scenario: A recipient's key file has been replaced
- **Given** a populated vault and a caller whose identity file holds a different key than the one in the recipient list
- **When** the caller writes secrets
- **Then** the command exits non-zero
- **And** the encrypted file is unchanged

#### Scenario: Re-keying is available and explicit
- **Given** a caller who cannot decrypt the existing vault
- **When** they need to replace its contents deliberately
- **Then** the error names the command that rotates the data key
- **And** no ordinary write path performs that rotation implicitly

### Requirement: A secret value survives storage unchanged

Storing and recovering a secret MUST return the value byte for byte, including
values that contain a newline, a tab, a leading or trailing space, an equals
sign, a quotation mark or a number sign. The path from the decrypted secrets to
the encrypted file MUST NOT pass through a format that cannot represent them.

#### Scenario: A multi-line private key
- **Given** a secret whose value is a four-line PEM private key
- **When** it is stored and then recovered
- **Then** the recovered value has the same four lines in the same order

#### Scenario: An unrelated secret is stored afterwards
- **Given** a stored multi-line secret
- **When** a different secret is stored in the same vault
- **Then** the multi-line secret is still recovered unchanged

#### Scenario: A stored secret is read back with get
- **Given** a stored secret whose value has four lines
- **When** it is read with the command that prints a single secret
- **Then** all four lines are printed unchanged

#### Scenario: A value containing a newline is written to an environment file
- **Given** a stored secret whose value contains a newline
- **When** the vault is written to a plain environment file
- **Then** the value is written double quoted with the newline escaped
- **And** reading that file back yields the original value

### Requirement: Values are interpreted according to their quoting

Parsing an environment file MUST interpret escape sequences only inside a double
quoted value, and only the sequences the formatter emits. An unquoted value and a
single quoted value MUST be taken literally, and an unrecognized sequence inside a
double quoted value MUST stay literal.

#### Scenario: A hand-written path containing backslashes
- **Given** a value written as a double quoted Windows path containing backslashes
- **When** the file is parsed
- **Then** the backslashes survive unchanged, because none of them forms a sequence the formatter emits

#### Scenario: A hand-written literal backslash-n
- **Given** a value written single quoted containing the two characters backslash and n
- **When** the file is parsed
- **Then** the value still contains those two characters

#### Scenario: Formatter output is re-readable
- **Given** any secret the formatter writes
- **When** the resulting file is parsed
- **Then** the recovered value equals the secret

### Requirement: Environment names that differ only by case are refused

Selecting an environment MUST fail when the file for that name does not exist and
a file whose name differs from it only by case does exist. The error MUST name
both. Selecting a name whose own file already exists MUST proceed.

#### Scenario: An environment differing only by case is selected
- **Given** a repository containing an encrypted file for the environment `dev`
- **When** a command selects the environment `DEV`
- **Then** it exits non-zero naming both `dev` and `DEV`
- **And** the file for `dev` is unchanged

#### Scenario: Both spellings already exist
- **Given** a repository containing encrypted files for both `dev` and `DEV`, created on a case-sensitive filesystem
- **When** a command selects `dev`
- **Then** the command proceeds against the file for `dev`
- **And** the installation check reports the pair and names how to consolidate them

#### Scenario: The scan cannot read a directory
- **Given** a repository containing a directory the process cannot read
- **When** a command selects an environment
- **Then** it exits non-zero naming the unreadable directory
- **And** it does not report that no collision exists

#### Scenario: A distinct environment is unaffected
- **Given** a repository containing an encrypted file for the environment `dev`
- **When** a command selects the environment `prod`
- **Then** the command proceeds normally

### Requirement: A recipient change stages every file before it replaces any

Adding or removing a recipient MUST decrypt every file it intends to rewrite
before writing the first one, MUST write every new file to a staging path before
replacing any existing file, and MUST record a marker naming the operation while
the replacement pass is in flight. The recipient set used for the new files MUST
be passed explicitly rather than reloaded from the configuration during the write.

#### Scenario: One target cannot be read
- **Given** a repository in which one encrypted file cannot be decrypted by the caller
- **When** a recipient is added
- **Then** the command exits non-zero before writing anything
- **And** the configuration and every encrypted file are unchanged

#### Scenario: One target cannot be written
- **Given** a repository in which one encrypted file cannot be written
- **When** a recipient is added
- **Then** the command exits non-zero
- **And** the report names every file that still serves the previous recipient set and every file that does not
- **And** the report names the command that completes the operation

#### Scenario: The replacement pass is interrupted
- **Given** a recipient change interrupted between replacing two files
- **When** any later command runs in that repository
- **Then** it reports the interrupted operation from the marker and names the command that completes it

#### Scenario: The new files are encrypted to the intended recipients
- **Given** a recipient change in a repository where the configuration is written after the files
- **When** the change completes
- **Then** every rewritten file serves the new recipient set, not the one the configuration held while the files were written

### Requirement: The editor is started the way the user configured it

The edit command MUST start the configured editor as a command line, so that an
editor configured with arguments runs as configured. A failure to start the
editor MUST be reported as a distinct error from a failure the editor itself
reported, and the command MUST exit with the editor's exit code when the editor
ran.

#### Scenario: The configured editor carries arguments
- **Given** an editor configured as a program followed by a flag
- **When** the edit command runs
- **Then** the program is started with that flag and with the temporary file
- **And** the command does not report an editor failure

#### Scenario: The configured editor does not exist
- **Given** an editor configured as a program that is not installed
- **When** the edit command runs
- **Then** the command exits non-zero stating that the editor could not be started
- **And** the message names the configured value

#### Scenario: The editor reports a failure
- **Given** an editor that exits with code 7
- **When** the edit command runs
- **Then** the command exits with code 7
- **And** the encrypted file is unchanged

### Requirement: Multi-file write commands run sequentially

Commands that rewrite more than one encrypted file MUST process them
sequentially. A concurrent implementation MUST NOT be introduced without
specifying what the command reports when some files succeed and others fail.

#### Scenario: Several services are rewritten
- **Given** a repository with three encrypted files
- **When** a command rewrites all of them
- **Then** they are processed one after another
- **And** a failure on the second is reported before the third is attempted
