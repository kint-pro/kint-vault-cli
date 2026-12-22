package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

func TestParseFileValid(t *testing.T) {
	content := `API_KEY=ENC[AES256_GCM,data:abc,iv:def,tag:ghi,type:str]
DB_HOST=ENC[AES256_GCM,data:xyz,iv:uvw,tag:rst,type:str]
kv_age_recipient_0=age1abc123
kv_age_key=wrapped_key_data
kv_mac=ENC[AES256_GCM,data:mac,iv:maciv,tag:mactag,type:str]
kv_version=2
`

	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}

	if len(ef.values) != 2 {
		t.Fatalf("expected 2 values, got %d", len(ef.values))
	}
	if ef.values["API_KEY"] != "ENC[AES256_GCM,data:abc,iv:def,tag:ghi,type:str]" {
		t.Fatalf("unexpected API_KEY: %s", ef.values["API_KEY"])
	}
	if len(ef.recipients) != 1 || ef.recipients[0] != "age1abc123" {
		t.Fatalf("unexpected recipients: %v", ef.recipients)
	}
	if ef.wrappedDataKey != "wrapped_key_data" {
		t.Fatalf("unexpected wrappedDataKey: %s", ef.wrappedDataKey)
	}
	if ef.mac != "ENC[AES256_GCM,data:mac,iv:maciv,tag:mactag,type:str]" {
		t.Fatalf("unexpected mac: %s", ef.mac)
	}
	if ef.version != FormatVersion {
		t.Fatalf("unexpected version: %s", ef.version)
	}
}

func TestParseFileMissingDataKey(t *testing.T) {
	content := `API_KEY=ENC[AES256_GCM,data:abc,iv:def,tag:ghi,type:str]
kv_mac=somemac
kv_version=2
`
	_, err := parseFile(content)
	if err == nil {
		t.Fatal("expected error for missing data key")
	}
}

func TestParseFileSkipsComments(t *testing.T) {
	content := `# this is a comment
API_KEY=ENC[AES256_GCM,data:abc,iv:def,tag:ghi,type:str]
# another comment
kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}
	if len(ef.values) != 1 {
		t.Fatalf("expected 1 value, got %d", len(ef.values))
	}
}

func TestParseFileSkipsEmptyLines(t *testing.T) {
	content := `

API_KEY=ENC[AES256_GCM,data:abc,iv:def,tag:ghi,type:str]

kv_age_key=wrapped
kv_mac=mac
kv_version=2

`
	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}
	if len(ef.values) != 1 {
		t.Fatalf("expected 1 value, got %d", len(ef.values))
	}
}

func TestParseFileRefusesALineWithoutASeparator(t *testing.T) {
	content := `NOEQ
API_KEY=ENC[AES256_GCM,data:abc,iv:def,tag:ghi,type:str]
kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	if _, err := parseFile(content); err == nil {
		t.Fatal("a line the format cannot express must be refused rather than skipped")
	}
}

func TestParseFileRefusesADuplicateKey(t *testing.T) {
	content := `API_KEY=ENC[AES256_GCM,data:abc,iv:def,tag:ghi,type:str]
API_KEY=ENC[AES256_GCM,data:xyz,iv:def,tag:ghi,type:str]
kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	if _, err := parseFile(content); err == nil {
		t.Fatal("a repeated key leaves it undecidable which value is authenticated, so it must be refused")
	}
}

func TestParseFileRefusesAnUnknownMetadataKey(t *testing.T) {
	content := `kv_age_key=wrapped
kv_unknown=whatever
kv_mac=mac
kv_version=2
`
	if _, err := parseFile(content); err == nil {
		t.Fatal("an unknown reserved-prefix line must be refused rather than dropped")
	}
}

func TestParseFileRefusesNonContiguousRecipientIndices(t *testing.T) {
	content := `kv_age_recipient_0=age1first
kv_age_recipient_2=age1third
kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	if _, err := parseFile(content); err == nil {
		t.Fatal("a gap in the recipient indices means a line went missing, so it must be refused")
	}
}

func TestParseFileRefusesARepeatedRecipientIndex(t *testing.T) {
	content := `kv_age_recipient_0=age1first
kv_age_recipient_0=age1second
kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	if _, err := parseFile(content); err == nil {
		t.Fatal("a repeated recipient index must be refused")
	}
}

func TestParseFileMultipleRecipients(t *testing.T) {
	content := `kv_age_recipient_0=age1first
kv_age_recipient_1=age1second
kv_age_recipient_2=age1third
kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}
	if len(ef.recipients) != 3 {
		t.Fatalf("expected 3 recipients, got %d", len(ef.recipients))
	}
}

func TestParseFileUnescapesDataKey(t *testing.T) {
	content := `kv_age_key=line1\\nline2\\nline3
kv_mac=mac
kv_version=2
`
	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}
	if !strings.Contains(ef.wrappedDataKey, "\n") {
		t.Fatal("wrappedDataKey should have unescaped newlines")
	}
}

func TestParseFileMetaPrefixNotInValues(t *testing.T) {
	content := `NORMAL=val
kv_age_key=wrapped
kv_mac=mac
kv_version=2
kv_age_recipient_0=age1abc
`
	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}
	if len(ef.values) != 1 {
		t.Fatalf("metadata should not appear in values, got %d", len(ef.values))
	}
	if _, ok := ef.values["NORMAL"]; !ok {
		t.Fatal("NORMAL should be in values")
	}
}

func TestEscapeUnescapeRoundtrip(t *testing.T) {
	tests := []string{
		"no newlines",
		"line1\nline2",
		"line1\nline2\nline3",
		"\n",
		"\n\n\n",
		"",
		"no backslashes here",
	}

	for _, tt := range tests {
		escaped := escapeLine(tt)
		if strings.Contains(escaped, "\n") {
			t.Fatalf("escaped should not contain real newlines: %q", escaped)
		}
		unescaped := unescapeLine(escaped)
		if unescaped != tt {
			t.Fatalf("roundtrip failed: got %q, want %q", unescaped, tt)
		}
	}
}

func TestParseFileValueWithEquals(t *testing.T) {
	content := `URL=ENC[AES256_GCM,data:abc=def==,iv:ghi,tag:jkl,type:str]
kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}
	if ef.values["URL"] != "ENC[AES256_GCM,data:abc=def==,iv:ghi,tag:jkl,type:str]" {
		t.Fatalf("value with equals not preserved: %s", ef.values["URL"])
	}
}

func TestParseFileEmptyValues(t *testing.T) {
	content := `kv_age_key=wrapped
kv_mac=mac
kv_version=2
`
	ef, err := parseFile(content)
	if err != nil {
		t.Fatalf("parseFile: %v", err)
	}
	if len(ef.values) != 0 {
		t.Fatalf("expected 0 values, got %d", len(ef.values))
	}
}

func TestCheckVersionRefusesAHigherVersion(t *testing.T) {
	err := checkVersion(".env.dev.enc", "99")
	if err == nil {
		t.Fatal("expected a refusal for a format version this build does not implement")
	}
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("expected a Refusal, got %T", err)
	}
	if !strings.Contains(err.Error(), "99") {
		t.Fatalf("the refusal must name the version it read, got %q", err)
	}
	if strings.Contains(err.Error(), "migrate") {
		t.Fatalf("a version above the implemented one is not migratable, got %q", err)
	}
}

func TestCheckVersionRefusesTheSupersededVersionNamingMigrate(t *testing.T) {
	err := checkVersion(".env.dev.enc", SupersededVersion)
	if err == nil {
		t.Fatal("expected a refusal for a file written under the superseded integrity rule")
	}
	if !strings.Contains(err.Error(), "kint-vault migrate") {
		t.Fatalf("the refusal must name the one-time migration command, got %q", err)
	}
}

func TestCheckVersionRefusesAMissingVersion(t *testing.T) {
	if err := checkVersion(".env.dev.enc", ""); err == nil {
		t.Fatal("expected a refusal for a file that records no format version")
	}
}

func TestCheckVersionAcceptsTheImplementedVersion(t *testing.T) {
	if err := checkVersion(".env.dev.enc", FormatVersion); err != nil {
		t.Fatalf("the implemented version must be accepted: %v", err)
	}
}

func writeRecipientRecord(t *testing.T, path string, recorded []string) {
	t.Helper()
	var lines []string
	for i, r := range recorded {
		lines = append(lines, fmt.Sprintf("kv_age_recipient_%d=%s", i, r))
	}
	lines = append(lines, "kv_age_key=wrapped", "kv_mac=mac", "kv_version="+FormatVersion)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newRecipient(t *testing.T) string {
	t.Helper()
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return identity.Recipient().String()
}

func TestGuardWideningNamesTheAddedRecipient(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	held, added := newRecipient(t), newRecipient(t)
	writeRecipientRecord(t, path, []string{held})

	configured := []string{held, added}
	err := GuardWidening(path, configured)
	if err == nil {
		t.Fatal("expected a routine write to refuse widening the recipient set")
	}
	if !strings.Contains(err.Error(), configured[1]) {
		t.Fatalf("the refusal must name the recipient it would have added, got %q", err)
	}
	if !strings.Contains(err.Error(), "rotate --all") {
		t.Fatalf("the refusal must name the command that re-keys every file to the configured recipients, got %q", err)
	}
	if strings.Contains(err.Error(), "add-recipient") {
		t.Fatalf("add-recipient answers \"Recipient already exists\" from this state, so naming it is a lockout, got %q", err)
	}
}

func TestGuardWideningAcceptsAnUnchangedSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	held := newRecipient(t)
	writeRecipientRecord(t, path, []string{held})

	configured := []string{held}
	if err := GuardWidening(path, configured); err != nil {
		t.Fatalf("a write that does not widen must proceed: %v", err)
	}
}

func TestGuardWideningAcceptsAFileThatDoesNotExist(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	configured := []string{newRecipient(t)}
	if err := GuardWidening(path, configured); err != nil {
		t.Fatalf("a vault that has no encrypted file yet must not be treated as widening: %v", err)
	}
}

func writeSupersededFile(t *testing.T, path string, secrets map[string]string, recipients []string, dataKey []byte, c *Cipher) {
	t.Helper()
	encLines, err := c.encryptAll(secrets, dataKey)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := wrapDataKey(dataKey, recipients)
	if err != nil {
		t.Fatal(err)
	}
	encMAC, err := c.encryptMAC(computeSupersededMAC(secrets, dataKey), dataKey)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	if encLines != "" {
		lines = append(lines, encLines)
	}
	for i, r := range recipients {
		lines = append(lines, fmt.Sprintf("kv_age_recipient_%d=%s", i, r))
	}
	lines = append(lines, "kv_age_key="+escapeLine(wrapped))
	lines = append(lines, "kv_mac="+encMAC)
	lines = append(lines, "kv_version="+SupersededVersion)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newIdentityFile(t *testing.T) string {
	t.Helper()
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "keys.txt")
	content := fmt.Sprintf("# public key: %s\n%s\n", identity.Recipient().String(), identity.String())
	if err := os.WriteFile(keyFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOPS_AGE_KEY_FILE", keyFile)
	return identity.Recipient().String()
}

func TestReadRefusesASupersededFileAndMigrationRewritesIt(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	secrets := map[string]string{"API_KEY": "legacy", "REGION": "eu-central-1"}
	dataKey, err := generateDataKey()
	if err != nil {
		t.Fatal(err)
	}
	writeSupersededFile(t, path, secrets, []string{pubkey}, dataKey, NewCipher())

	_, err = ReadEncryptedFile(path, []string{pubkey})
	if err == nil {
		t.Fatal("a file written under the superseded integrity rule must be refused")
	}
	if !strings.Contains(err.Error(), "kint-vault migrate") {
		t.Fatalf("the refusal must name the one-time migration command, got %q", err)
	}

	if err := MigrateEncryptedFile(path); err != nil {
		t.Fatalf("migration must read the superseded file: %v", err)
	}

	recovered, err := ReadEncryptedFile(path, []string{pubkey})
	if err != nil {
		t.Fatalf("the migrated file must read under the current rule: %v", err)
	}
	for k, want := range secrets {
		if recovered[k] != want {
			t.Fatalf("key %s came back as %q, want %q", k, recovered[k], want)
		}
	}
	version, err := RecordedVersion(path)
	if err != nil {
		t.Fatal(err)
	}
	if version != FormatVersion {
		t.Fatalf("migration must record version %s, got %q", FormatVersion, version)
	}
}

func TestMigrationRefusesAFileThatIsNotSuperseded(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	if err := WriteEncryptedFile(path, map[string]string{"A": "1"}, []string{pubkey}); err != nil {
		t.Fatal(err)
	}
	if err := MigrateEncryptedFile(path); err == nil {
		t.Fatal("migration must refuse a file that already records the implemented version")
	}
}

func TestASupersededVersionFieldOnACurrentFileIsNotAWayBack(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	if err := WriteEncryptedFile(path, map[string]string{"A": "1"}, []string{pubkey}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	downgraded := strings.Replace(string(content), "kv_version="+FormatVersion, "kv_version="+SupersededVersion, 1)
	if err := os.WriteFile(path, []byte(downgraded), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ReadEncryptedFile(path, []string{pubkey}); err == nil {
		t.Fatal("a downgraded version field must not be read")
	}
	err = MigrateEncryptedFile(path)
	if err == nil {
		t.Fatal("the superseded integrity rule must not open a file written under the current one")
	}
	var integrity *IntegrityFailure
	if !errors.As(err, &integrity) {
		t.Fatalf("the refusal must be an integrity failure, got %T: %v", err, err)
	}
}

func TestMigrationTrustsTheRecordedRecipientListAndRotationFollowsIt(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	dataKey, err := generateDataKey()
	if err != nil {
		t.Fatal(err)
	}
	writeSupersededFile(t, path, map[string]string{"A": "1"}, []string{pubkey}, dataKey, NewCipher())

	other := newRecipient(t)
	configured := []string{pubkey, other}
	if err := MigrateEncryptedFile(path); err != nil {
		t.Fatalf("migration converts the format and must not arbitrate the recipient list: %v", err)
	}

	after, err := recordedFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !sameRecipientSets(after.recipients, []string{pubkey}) {
		t.Fatalf("migration must keep the recipient list the file already had, got %v", after.recipients)
	}

	if _, err := ReadEncryptedFile(path, configured); err == nil {
		t.Fatal("the migrated file still disagrees with the configuration and must be refused")
	}

	previous, err := DecryptForRekey(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := ReKeyEncryptedFile(path, previous, configured); err != nil {
		t.Fatalf("rotating to the configured set must succeed after migration: %v", err)
	}
	if _, err := ReadEncryptedFile(path, configured); err != nil {
		t.Fatalf("migrate followed by rotate must resolve the disagreement: %v", err)
	}
}

func TestWritingOverASupersededFileIsRefusedOutsideMigration(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	dataKey, err := generateDataKey()
	if err != nil {
		t.Fatal(err)
	}
	writeSupersededFile(t, path, map[string]string{"A": "1"}, []string{pubkey}, dataKey, NewCipher())
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	err = WriteEncryptedFile(path, map[string]string{"B": "2"}, []string{pubkey})
	if err == nil {
		t.Fatal("the write path itself must refuse a file recorded under the superseded rule")
	}
	if !strings.Contains(err.Error(), "kint-vault migrate") {
		t.Fatalf("the refusal must name the migration command, got %q", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("a refused write must leave the file byte-identical")
	}
}

func TestMigrationRefusesAFileThatDoesNotExist(t *testing.T) {
	newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	if err := MigrateEncryptedFile(path); err == nil {
		t.Fatal("migration must refuse a file that is not there")
	}
}

func TestGuardNarrowingRefusesDroppingARecordedRecipient(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	held, granted := newRecipient(t), newRecipient(t)

	if err := GuardNarrowing(path, []string{held, granted}, []string{held}); err == nil {
		t.Fatal("re-keying to a configuration that lists fewer recipients must not revoke access as a side effect")
	} else {
		if !strings.Contains(err.Error(), granted) {
			t.Fatalf("the refusal must name the recipient it would have dropped, got %q", err)
		}
		if !strings.Contains(err.Error(), "add-recipient "+granted) {
			t.Fatalf("the refusal must name the command that keeps the recipient, got %q", err)
		}
		if !strings.Contains(err.Error(), "remove-recipient "+granted) {
			t.Fatalf("the refusal must name the command that drops the recipient deliberately, got %q", err)
		}
	}

	if err := GuardNarrowing(path, []string{held}, []string{held, granted}); err != nil {
		t.Fatalf("widening is not narrowing and must pass: %v", err)
	}
}

func TestMACSeparatesTheSecretsFromTheRecipients(t *testing.T) {
	dataKey, err := generateDataKey()
	if err != nil {
		t.Fatal(err)
	}
	withSecret := computeMAC(map[string]string{"K": "V"}, []string{"R"}, FormatVersion, dataKey)
	withoutSecret := computeMAC(map[string]string{}, []string{"K", "V", "R"}, FormatVersion, dataKey)
	if withSecret == withoutSecret {
		t.Fatal("the boundary between the secrets and the recipients must be inside the authenticated stream")
	}
}

func TestIntegrityFailureIsDistinctFromAMissingKey(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	if err := WriteEncryptedFile(path, map[string]string{"A": "1"}, []string{pubkey}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	forged := strings.Replace(string(content),
		"kv_age_recipient_0="+pubkey,
		"kv_age_recipient_0="+newRecipient(t), 1)
	if err := os.WriteFile(path, []byte(forged), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = ReadEncryptedFile(path, []string{pubkey})
	if err == nil {
		t.Fatal("a forged recipient entry must be refused, because the MAC covers it")
	}
	var integrity *IntegrityFailure
	if !errors.As(err, &integrity) {
		t.Fatalf("a MAC failure must be reported as an integrity failure, got %T: %v", err, err)
	}
	for _, overwriting := range []string{"rotate --all", "add-recipient", "push"} {
		if strings.Contains(err.Error(), overwriting) {
			t.Fatalf("an integrity failure must not name %q, which overwrites the evidence: %q", overwriting, err)
		}
	}
}

func TestRotatingToTheConfiguredSetResolvesTheWideningRefusal(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	if err := WriteEncryptedFile(path, map[string]string{"A": "1"}, []string{pubkey}); err != nil {
		t.Fatal(err)
	}
	other := newRecipient(t)
	configured := []string{pubkey, other}

	err := GuardWidening(path, configured)
	if err == nil {
		t.Fatal("a routine write must refuse to widen the recipient set")
	}
	if !strings.Contains(err.Error(), "rotate --all") {
		t.Fatalf("the refusal must name rotate --all, got %q", err)
	}

	previous, err := DecryptForRekey(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := ReKeyEncryptedFile(path, previous, configured); err != nil {
		t.Fatalf("the command the refusal named must succeed from this state: %v", err)
	}
	if err := GuardWidening(path, configured); err != nil {
		t.Fatalf("after the named command the refused write must proceed: %v", err)
	}
	if _, err := ReadEncryptedFile(path, configured); err != nil {
		t.Fatalf("the re-keyed file must read back: %v", err)
	}
}

func TestUpdateCarriesTheWrappedKeyAcrossAReorderedRecipientList(t *testing.T) {
	pubkey := newIdentityFile(t)
	path := filepath.Join(t.TempDir(), ".env.dev.enc")
	other := newRecipient(t)
	configured := []string{pubkey, other}
	if err := WriteEncryptedFile(path, map[string]string{"A": "1"}, configured); err != nil {
		t.Fatal(err)
	}
	previous, err := DecryptForRekey(path)
	if err != nil {
		t.Fatal(err)
	}

	reordered := []string{other, pubkey}
	if err := UpdateEncryptedFile(path, previous.Secrets, reordered, previous); err != nil {
		t.Fatal(err)
	}
	after, err := recordedFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.wrappedDataKey != previous.WrappedDataKey {
		t.Fatal("reordering the configured recipients must not re-wrap the data key")
	}
}
