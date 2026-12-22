# kint-vault

[![CI](https://github.com/kint-pro/kint-vault-cli/actions/workflows/ci.yaml/badge.svg)](https://github.com/kint-pro/kint-vault-cli/actions/workflows/ci.yaml)
[![Go](https://img.shields.io/github/go-mod/go-version/kint-pro/kint-vault-cli)](https://go.dev/)
[![License](https://img.shields.io/badge/license-proprietary-red.svg)](LICENSE)

Unified secrets management CLI powered by [age](https://github.com/FiloSottile/age) encryption.

Single binary, zero dependencies. Encrypts secrets directly in your repo, with no cloud service, no login, no infrastructure.

## Quick Start

```bash
curl -sfL https://raw.githubusercontent.com/kint-pro/kint-vault-cli/main/install.sh | sh
cd your-project
kint-vault init                  # setup encryption
kint-vault pull                  # decrypt secrets → .env
```

If this is a new project, see [Setup a project](#setup-a-project) below.

## Installation

### Homebrew (macOS / Linux)

```bash
brew install kint-pro/tap/kint-vault
```

### macOS / Linux (script)

```bash
curl -sfL https://raw.githubusercontent.com/kint-pro/kint-vault-cli/main/install.sh | sh
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/kint-pro/kint-vault-cli/main/install.ps1 | iex
```

### Go

```bash
go install github.com/kint-pro/kint-vault-cli/cmd/kint-vault@latest
```

Verify:

```bash
kint-vault --version
kint-vault doctor
```

## Commands

| Command | Description |
|---------|-------------|
| `kint-vault init` | Initialize project config, generate age key |
| `kint-vault pull` | Decrypt secrets to `.env` |
| `kint-vault push` | Encrypt `.env` to vault |
| `kint-vault run -- <cmd>` | Run a command with secrets injected as env vars |
| `kint-vault set KEY=VALUE` | Set one or more secrets |
| `kint-vault get KEY` | Get a single secret value |
| `kint-vault delete KEY` | Delete one or more secrets |
| `kint-vault list` | List all secret keys |
| `kint-vault diff` | Show differences between local `.env` and encrypted vault |
| `kint-vault edit` | Edit encrypted secrets in `$EDITOR` |
| `kint-vault rotate` | Rotate data encryption key |
| `kint-vault migrate` | Rewrite encrypted files written under a superseded format version |
| `kint-vault add-recipient` | Add a team member's age public key |
| `kint-vault remove-recipient` | Remove a team member's age public key |
| `kint-vault validate` | Check secrets against `.env.example` template |
| `kint-vault doctor` | Verify installation and setup |
| `kint-vault env [name]` | Show or switch the active environment |

## Usage

### Setup a project

```bash
kint-vault init                    # interactive setup
kint-vault init --env production   # set default environment
kint-vault init --force            # overwrite existing config
```

This creates:
- `.kint-vault.yaml`: project config with recipients (commit to git)
- `.env.{env}.enc` for the chosen environment, holding no secrets yet (commit to git)
- Age key pair (never commit):
  - macOS: `~/Library/Application Support/sops/age/keys.txt`
  - Linux: `~/.config/sops/age/keys.txt`
  - Windows: `%AppData%\sops\age\keys.txt`

### Pull secrets

```bash
kint-vault pull                    # decrypt → .env (shows diff + confirms if .env exists)
kint-vault pull --force            # overwrite without confirmation
kint-vault pull --all              # decrypt all services (monorepo)
kint-vault pull -o .env.local      # custom output file
kint-vault pull --json             # JSON to stdout
kint-vault pull --stdout           # plain text to stdout
kint-vault pull --env production   # decrypt .env.production.enc
```

If `.env` already exists, `pull` shows a colored diff and asks before overwriting. On overwrite, the previous values are printed so you can copy them if needed.

### Push secrets

```bash
kint-vault push                    # encrypt .env (with confirmation)
kint-vault push -y                 # skip confirmation
kint-vault push -f .env.staging    # encrypt specific file
kint-vault push --all              # encrypt all .env files (monorepo)
```

### Run with secrets

```bash
kint-vault run -- python train.py
kint-vault run --env production -- npm start
```

### Manage secrets

```bash
kint-vault set API_KEY=sk-123 DB_HOST=localhost
kint-vault get API_KEY
kint-vault delete API_KEY OLD_KEY     # confirms before deleting
kint-vault delete API_KEY -y          # skip confirmation
kint-vault list
kint-vault list --json
```

### Multi-line and quoted values

`set`, `get`, `edit` and `delete` move secrets as a map, not as `.env` text, so a
value containing a newline is stored and read back exactly:

```bash
kint-vault set TLS_KEY="$(cat private.pem)"
kint-vault get TLS_KEY        # prints the key, all lines intact
```

Writing that value into a plain `.env` file, which `pull` does, needs quoting
because `.env` is line-oriented. `push` and `pull` follow one rule:

- An unquoted value and a single-quoted value are taken literally. No escape
  sequence is interpreted, so `KEY='C:\Users\name'` keeps its backslashes.
- A double-quoted value has `\n`, `\r`, `\t`, `\\` and `\"` interpreted, and
  nothing else. An unrecognized sequence such as `\U` stays literal.
- `pull` writes a value double-quoted and escaped only when it needs it. Every
  other value is written unquoted, unchanged.

### Edit encrypted secrets directly

```bash
kint-vault edit
```

Decrypts → opens `$EDITOR` → re-encrypts on save.

### Validate secrets

Create a `.env.example` with required keys (values can be empty):

```
API_KEY=
DATABASE_URL=
REDIS_URL=
```

Then validate:

```bash
kint-vault validate                   # check all keys exist
kint-vault validate --strict          # also flag extra keys not in template
kint-vault validate -t .env.required  # custom template file
kint-vault validate --json            # machine-readable output
kint-vault validate --all             # all services (monorepo)
```

### Diff local vs encrypted

```bash
kint-vault diff                    # single project
kint-vault diff --json             # machine-readable output
kint-vault diff --all              # all services (monorepo)
```

```
  + NEW_KEY=value (remote only)
  - OLD_KEY=value (local only)
  ~ API_KEY: old_value → new_value
```

Output is colored in terminals (`+` green, `-` red, `~` yellow). Long values are truncated.

### Switch environments

```bash
kint-vault env              # show current
kint-vault env production   # switch to production
```

Environments map to encrypted files: `dev` → `.env.dev.enc`, `production` → `.env.production.enc`.

### Rotate encryption key

```bash
kint-vault rotate                  # single project
kint-vault rotate --all            # all services (monorepo)
```

Re-encrypts all values with fresh encryption. Use after removing a team member.

### Diagnose issues

```bash
kint-vault doctor
```

```
  ✓ Config file (.kint-vault.yaml) (age)
  ✓ age key exists (age1abc123...)
  ✓ Recipients configured (3 recipient(s))
  ✓ Your key in recipients
  ✓ Encrypted file (.env.dev.enc)
  ✓ Decryption works (5 secrets)
  ✓ Format version (.env.dev.enc) (2)
  ✓ Integrity verified (.env.dev.enc)
  ✓ Recorded recipients match configuration (.env.dev.enc)
```

`doctor` runs those three checks for every `.env.*.enc` file in the repository, not
only the one for the active environment. The recipient check compares the
`kv_age_recipient_N` lines inside a file against the configured recipients: a
disagreement is what an interrupted recipient change leaves behind, and the repair
depends on which side is ahead. When the configuration lists somebody the file does not
serve, `kint-vault rotate --all` repairs it. When the file records somebody the
configuration does not list, re-keying it would revoke access that was just granted, so
`doctor` names `kint-vault add-recipient <key>` to keep that recipient and
`kint-vault remove-recipient <key>` to complete a revocation, and `rotate` refuses until
one of the two has run. The version check names `kint-vault migrate` for a file nobody
migrated yet.

## Team Onboarding

### New developer joins

```bash
# 1. Install prerequisites (see above) and kint-vault
go install github.com/kint-pro/kint-vault-cli/cmd/kint-vault@latest

# 2. Clone project and initialize
git clone <your-project> && cd <your-project>
kint-vault init

# 3. Share public key with team lead
# Output from init: "Your public key: age1abc123..."
```

`init` inside a vault that already exists prints your public key and stops. It never
adds you to the shared recipient list, because that list is what decides who can read
the vault. A current recipient grants access with `add-recipient`, and that change is
visible in the git diff of `.kint-vault.yaml` and of every `.env.*.enc` it rewrites.

`init` in a directory that holds encrypted files but no `.kint-vault.yaml` refuses and
names them. Writing a configuration there would record your key as the only recipient of
files wrapped for a set the command cannot determine; restore the configuration that
belongs to them with `git checkout -- .kint-vault.yaml`, or ask a current recipient for a
copy. When the configuration is there and you are already a recipient, `init` reports the
vault as initialized and writes the encrypted file for the configured environment if it
is missing, so every later command finds a file rather than a hole.

An ordinary `push`, `set`, `edit` or `delete` never widens the recipient set of an
existing file. When the configuration lists somebody the file does not serve, the
command refuses and names `kint-vault rotate --all`, which re-keys every file to the
configured recipients. A recipient list edited by hand therefore cannot be turned into
access by somebody else's routine write.

A write into an existing file also stops when that file cannot be read. Only a file that
is genuinely absent is created fresh; every other failure to open the existing vault
refuses the write, so a caller whose key does not open it can no longer replace it with
a vault holding just their own `.env`.

### Team lead adds the new developer

```bash
kint-vault add-recipient age1abc123...
git add .kint-vault.yaml .env.*.enc
git commit -m "add developer to vault"
git push
```

### New developer can now decrypt

```bash
git pull
kint-vault pull
```

### Remove a developer

```bash
kint-vault remove-recipient age1abc123...
git add .kint-vault.yaml .env.*.enc
git commit -m "remove developer from vault"
```

This re-encrypts every encrypted file for the remaining recipients and generates a new
data key for each, so a copy of the previous wrapped key is useless. It cannot reach
the ciphertext already in git history: the removed developer keeps the ability to
decrypt every version committed before the removal. Change the affected secret values
themselves when that matters.

When one of the files cannot be written, the command exits non-zero and names both the
files it already re-keyed and every file that still serves the removed key, together
with `kint-vault remove-recipient <key>`, which finishes the job from that state even
though the configuration no longer lists the key.

## Monorepo

Commands with `--all` find all `.env.{env}.enc` files recursively and operate on each
service independently. The search covers the configuration root itself and every
directory below it. It skips `.git`, `node_modules`, `__pycache__`, `.venv` and `venv`
silently, and names every other dot directory and every directory with its own
`.kint-vault.yaml` it left out (see below). A directory the process cannot read aborts the command by name rather than
counting as empty, and a search that matches no file exits non-zero naming the
environment and the directory it searched.

```bash
kint-vault pull --all              # decrypt all services
kint-vault push --all              # encrypt all services
kint-vault diff --all              # diff all services
kint-vault validate --all          # validate all services
kint-vault rotate --all            # rotate keys for all services
kint-vault list --all              # list keys for all services
```

### Several recipient groups in one repo

A directory with its own `.kint-vault.yaml` is a separate vault with its own recipient
list. Use it for secrets only part of the team may read, for example a `vault/developer/`
folder for developers:

```bash
cd vault/developer
kint-vault init --env dev                 # creates this group's config, you as its only recipient
kint-vault add-recipient age1dev...       # grants access to this group only
kint-vault push
```

Every command uses the nearest `.kint-vault.yaml` above the working directory, so a
command run inside `vault/developer/` reads and writes only that group's config and
files. A walk from the parent (`--all`, `doctor`, `rotate`, `add-recipient`,
`remove-recipient`) stops at the group's directory and prints
`Did not look inside vault/developer`: the parent never re-encrypts, repairs or reports
the group's files against its own recipient list, and parent recipients gain no access
to the group. `init` inside the group never touches the parent config.

To act on a group, run the command inside its directory. Groups may nest; each
directory belongs to the nearest config above it.

## CI/CD

### Setup

```bash
# generate a CI-only age key
age-keygen -o ci-key.txt
# note the public key from output: age1abc...

# add as recipient
kint-vault add-recipient age1abc...
git add .kint-vault.yaml .env.*.enc
git commit -m "add CI key" && git push
```

Store the private key from `ci-key.txt` as a GitHub Secret named `SOPS_AGE_KEY`.

### GitHub Actions

```yaml
- name: Decrypt secrets
  env:
    SOPS_AGE_KEY: ${{ secrets.SOPS_AGE_KEY }}
  run: kint-vault pull --force
```

Or inject secrets without writing to disk:

```yaml
- name: Run tests with secrets
  env:
    SOPS_AGE_KEY: ${{ secrets.SOPS_AGE_KEY }}
  run: kint-vault run -- npm test
```

All commands work with `SOPS_AGE_KEY`, so no key file is needed. Use `--force`, `-y`, and `--json` flags to avoid interactive prompts.

## Configuration

### `.kint-vault.yaml`

Lives in your project root. Commit to git.

```yaml
env: dev
recipients:
  - age1abc...
  - age1def...
  - age1ghi...
```

| Field | Description |
|-------|-------------|
| `env` | Default environment (dev, staging, production) |
| `recipients` | List of age public keys that can decrypt secrets |
| `min_version` | Optional. Oldest kint-vault release that may work on this vault, e.g. `0.3.0` |

Every command accepts `--env` to override the default environment.

### Requiring a minimum version

Set `min_version` once a vault holds files an older release cannot read (after
`kint-vault migrate`, for example). Any older release then stops before it runs a
command, exits with code `3` and prints the command that installs the latest release:

```
ERROR: kint-vault 0.2.0 is older than 0.3.0, which this repository requires (min_version in /repo/.kint-vault.yaml).
Install the latest version: brew upgrade kint-pro/tap/kint-vault
In CI, raise the pinned kint-vault version to 0.3.0 or later
```

The install command matches how the binary was installed: `brew upgrade` for
Homebrew, `install.sh` on macOS and Linux otherwise, `install.ps1` on Windows. Exit
code `3` means "upgrade, then rerun", so a coding agent can do both without asking.
CI jobs that download a pinned release must raise the pinned version themselves.
Releases before 0.3.0 ignore `min_version` and fail on format version 2 files with
`Decryption failed`; tell agents in the repository's CLAUDE.md or AGENTS.md to
upgrade when `kint-vault --version` prints an older release.

An interrupted `add-recipient` or `remove-recipient` records the pending change in
the user's own config directory (`kint-vault/pending/`), never in the repository, so
a commit cannot plant a command for other users to run.

### Environment variables

| Variable | Description |
|----------|-------------|
| `SOPS_AGE_KEY` | Age private key content (for CI/CD, instead of key file) |
| `SOPS_AGE_KEY_FILE` | Override age key file location (default: `~/.config/sops/age/keys.txt`) |
| `NO_COLOR` | Disable colored output |

### Encrypted files

Encrypted files (`.env.dev.enc`, `.env.production.enc`) are committed to git. Keys are in cleartext, values encrypted with AES-256-GCM:

```
API_KEY=ENC[AES256_GCM,data:abc...,iv:...,tag:...,type:str]
DB_HOST=ENC[AES256_GCM,data:xyz...,iv:...,tag:...,type:str]
kv_age_recipient_0=age1abc...
kv_age_key=-----BEGIN AGE ENCRYPTED FILE-----\n...
kv_mac=ENC[AES256_GCM,data:...,iv:...,tag:...,type:str]
kv_version=2
```

## Recovering from an overwritten vault

Before this version, `push` by someone who could not decrypt the existing vault
silently replaced it with a fresh data key, keeping only the secrets in that
person's local `.env`. If that happened to a repository before upgrading, the
prior ciphertext is very likely still recoverable from git history, provided a
recipient key from that time still exists:

```bash
git log -- .env.dev.enc                 # find the commit before the destructive push
git show <commit>:.env.dev.enc > .env.dev.enc
kint-vault get SOME_KEY                 # confirm it decrypts with an old-enough key
```

`push` now refuses instead of overwriting when it cannot read the existing file,
so this should not recur.

## How It Works

1. Each developer has an **age key pair** (private key stays local, public key shared)
2. A random **data key** (AES-256) encrypts each secret value individually
3. The data key is wrapped with **every recipient's age public key**
4. Any recipient can unwrap the data key with their private key → decrypt the values
5. Adding/removing recipients only changes who can unwrap the data key
6. A **MAC** (HMAC-SHA256, encrypted) covers the secret keys and values, the recorded
   recipient entries as a sorted set, and the recorded format version, so tampering
   with any of them is detected. An integrity failure is reported as one, and never as
   your key being absent from the recipients
7. Reading a file compares its recorded `kv_version` against the format this build
   implements and refuses any other version by name, rather than decrypting it on a
   best-effort basis
8. What the MAC cannot show: age X25519 stanzas are recipient-unlinkable, so nobody can
   ask which public keys the wrapped data key would open for. Somebody who can already
   decrypt can add a stanza for a recipient they do not list, and no reader can detect
   it. The git diff of `.kint-vault.yaml` and of the `kv_age_recipient_N` lines is the
   control that matters

## Format Version 2

Files written before this version record `kv_version=1`. Their MAC covered only the
secret keys and values, which left the recorded recipient entries unauthenticated, so
version 1 is refused rather than read.

```bash
kint-vault migrate                 # reads every version 1 file and rewrites it as version 2
```

Migrate once per repository, then commit the result. `kint-vault doctor` names every
file that still records the superseded version. Migration converts the format and keeps
the recipient list the file already records; it does not arbitrate that list against the
configuration. When the two differ, which is what a repository that ever changed a
recipient before the discovery fix looks like, `kint-vault rotate --all` re-keys the
migrated file to the configured recipients afterwards. A run that cannot read one file
reports how many it migrated before it stopped.

There is one hazard in the rollout, and it has no fix inside the tool. A teammate still
running an older binary who reads a version 2 file fails the old MAC check and sees
`MAC verification failed - file may be tampered`, which is a false alarm rather than an
upgrade prompt. The sequence is therefore: everybody upgrades first, then one person
runs `kint-vault migrate` once and commits it.

A version field edited back to `1` is not a way back. The version is inside the MAC, so
the superseded rule cannot open a file written under the current one.

## License

Proprietary, all rights reserved by kint UG (haftungsbeschränkt) i.G. See [LICENSE](LICENSE). Versions up to v0.1.5 remain Apache-2.0.
