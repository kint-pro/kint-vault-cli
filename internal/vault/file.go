package vault

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/kint-pro/kint-vault-cli/internal/config"
)

var recipientIndexRe = regexp.MustCompile(`^` + recipientKey + `(\d+)$`)

const (
	FormatVersion     = "2"
	SupersededVersion = "1"
	metaPrefix        = "kv_"
	recipientKey      = "age_recipient_"
	dataKeyKey        = "age_key"
	macKey            = "mac"
	versionKey        = "version"
)

type Refusal struct {
	Message string
}

func (r *Refusal) Error() string {
	return r.Message
}

func refusef(format string, args ...interface{}) error {
	return &Refusal{Message: fmt.Sprintf(format, args...)}
}

type IntegrityFailure struct {
	Message string
}

func (i *IntegrityFailure) Error() string {
	return i.Message
}

func integrityf(format string, args ...interface{}) error {
	return &IntegrityFailure{Message: fmt.Sprintf(format, args...)}
}

type encryptedFile struct {
	values         map[string]string
	wrappedDataKey string
	recipients     []string
	mac            string
	version        string
}

type DecryptResult struct {
	Secrets        map[string]string
	DataKey        []byte
	Cipher         *Cipher
	Recipients     []string
	WrappedDataKey string
}

type Audit struct {
	Recipients  []string
	SecretCount int
	Version     string
	Integrity   error
}

func ValidateRecipients(recipients []string) error {
	if len(recipients) == 0 {
		return refusef("no recipients configured. Run: kint-vault init")
	}
	for _, pk := range recipients {
		if _, err := age.ParseX25519Recipient(pk); err != nil {
			return refusef("invalid recipient %s: %v", pk, err)
		}
	}
	return nil
}

func renderFile(path string, secrets map[string]string, recipients []string, dataKey []byte, c *Cipher, carriedWrappedKey string, mode writeMode) ([]byte, error) {
	for k := range secrets {
		if strings.HasPrefix(k, metaPrefix) {
			return nil, fmt.Errorf("key %q uses reserved prefix %q", k, metaPrefix)
		}
	}

	if err := ValidateRecipients(recipients); err != nil {
		return nil, err
	}

	if err := guardTarget(path, mode); err != nil {
		return nil, err
	}

	encLines, err := c.encryptAll(secrets, dataKey)
	if err != nil {
		return nil, err
	}

	wrappedKey := carriedWrappedKey
	if wrappedKey == "" {
		wrappedKey, err = wrapDataKey(dataKey, recipients)
		if err != nil {
			return nil, err
		}
	}

	mac := computeMAC(secrets, recipients, FormatVersion, dataKey)
	encMAC, err := c.encryptMAC(mac, dataKey)
	if err != nil {
		return nil, err
	}

	var lines []string
	if encLines != "" {
		lines = append(lines, encLines)
	}

	for i, r := range recipients {
		lines = append(lines, fmt.Sprintf("%s%s%d=%s", metaPrefix, recipientKey, i, r))
	}
	lines = append(lines, fmt.Sprintf("%s%s=%s", metaPrefix, dataKeyKey, escapeLine(wrappedKey)))
	lines = append(lines, fmt.Sprintf("%s%s=%s", metaPrefix, macKey, encMAC))
	lines = append(lines, fmt.Sprintf("%s%s=%s", metaPrefix, versionKey, FormatVersion))

	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func writeFile(path string, secrets map[string]string, recipients []string, dataKey []byte, c *Cipher, carriedWrappedKey string, mode writeMode) error {
	content, err := renderFile(path, secrets, recipients, dataKey, c, carriedWrappedKey, mode)
	if err != nil {
		return err
	}
	return config.AtomicWrite(path, content)
}

func WriteEncryptedFile(path string, secrets map[string]string, recipients []string) error {
	dataKey, err := generateDataKey()
	if err != nil {
		return err
	}
	return writeFile(path, secrets, recipients, dataKey, NewCipher(), "", writeCurrent)
}

func UpdateEncryptedFile(path string, secrets map[string]string, recipients []string, previous *DecryptResult) error {
	carried := ""
	if sameRecipientSets(previous.Recipients, recipients) {
		carried = previous.WrappedDataKey
	}
	return writeFile(path, secrets, recipients, previous.DataKey, previous.Cipher, carried, writeCurrent)
}

func ReKeyEncryptedFile(path string, previous *DecryptResult, recipients []string) error {
	dataKey, err := generateDataKey()
	if err != nil {
		return err
	}
	return writeFile(path, previous.Secrets, recipients, dataKey, previous.Cipher, "", writeCurrent)
}

func StageReKeyedFile(target, staged string, previous *DecryptResult, recipients []string) error {
	dataKey, err := generateDataKey()
	if err != nil {
		return err
	}
	content, err := renderFile(target, previous.Secrets, recipients, dataKey, previous.Cipher, "", writeCurrent)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(staged), 0o700); err != nil {
		return err
	}
	return os.WriteFile(staged, content, 0o600)
}

func ReplaceWithStagedFile(staged, target string) error {
	return os.Rename(staged, target)
}

type writeMode int

const (
	writeCurrent writeMode = iota
	writeMigration
)

func guardTarget(path string, mode writeMode) error {
	if _, err := os.Stat(path); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		if mode == writeMigration {
			return refusef("%s does not exist, so there is nothing to migrate", path)
		}
		return nil
	}
	ef, err := recordedFile(path)
	if err != nil {
		return err
	}
	if mode == writeMigration {
		return checkSupersededVersion(path, ef.version)
	}
	return checkVersion(path, ef.version)
}

func checkVersion(path, version string) error {
	switch version {
	case FormatVersion:
		return nil
	case SupersededVersion:
		return refusef("%s records format version %s, which a superseded integrity rule wrote. Run once: kint-vault migrate", path, SupersededVersion)
	default:
		return refusef("%s records format version %q, and this build implements version %s.\nInstall the latest version: %s", path, version, FormatVersion, config.UpgradeCommand())
	}
}

func checkSupersededVersion(path, version string) error {
	if version == SupersededVersion {
		return nil
	}
	return refusef("%s records format version %q, and migration reads version %s only", path, version, SupersededVersion)
}

func openFile(path string) (*encryptedFile, []byte, *Cipher, map[string]string, error) {
	ef, err := recordedFile(path)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	identities, err := loadIdentities()
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("Decryption failed for %s: %v", path, err)
	}

	dataKey, err := unwrapDataKey(ef.wrappedDataKey, identities)
	if err != nil {
		if own, ownErr := ownRecipient(identities); ownErr == nil && contains(ef.recipients, own) {
			return nil, nil, nil, nil, refusef("%s records %s among its recipients but its wrapped data key does not open for that key. Ask a current recipient to run: kint-vault rotate --all", path, own)
		}
		return nil, nil, nil, nil, fmt.Errorf("Decryption failed for %s. The file exists and your key does not open it, so it was left untouched.\nAsk a current recipient to run: kint-vault add-recipient <your public key>. To see your key: kint-vault doctor", path)
	}

	c := NewCipher()
	secrets, err := c.decryptAll(ef.values, dataKey)
	if err != nil {
		return nil, nil, nil, nil, integrityf("Decryption failed for %s: %v, so the file has been altered since it was written. Recover it from the commit before the change: git checkout HEAD -- %s", path, err, path)
	}
	return ef, dataKey, c, secrets, nil
}

func verifyMAC(path string, ef *encryptedFile, c *Cipher, dataKey []byte, expected string) error {
	if ef.mac == "" {
		return integrityf("%s carries no integrity value, so its contents cannot be authenticated", path)
	}
	stored := ef.mac
	if isEncryptedValue(stored) {
		decrypted, err := c.decryptMAC(stored, dataKey)
		if err != nil {
			return integrityf("%s fails its integrity check: the recorded integrity value does not decrypt", path)
		}
		stored = decrypted
	}
	if stored != expected {
		return integrityf("%s fails its integrity check: the recorded integrity value does not match its contents, its recipients or its format version", path)
	}
	return nil
}

func readFile(path string) (*DecryptResult, error) {
	ef, dataKey, c, secrets, err := openFile(path)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(path, ef.version); err != nil {
		return nil, err
	}
	if err := verifyMAC(path, ef, c, dataKey, computeMAC(secrets, ef.recipients, ef.version, dataKey)); err != nil {
		return nil, err
	}

	return &DecryptResult{
		Secrets:        secrets,
		DataKey:        dataKey,
		Cipher:         c,
		Recipients:     ef.recipients,
		WrappedDataKey: ef.wrappedDataKey,
	}, nil
}

func MigrateEncryptedFile(path string) error {
	ef, dataKey, c, secrets, err := openFile(path)
	if err != nil {
		return err
	}
	if err := checkSupersededVersion(path, ef.version); err != nil {
		return err
	}
	if err := verifyMAC(path, ef, c, dataKey, computeSupersededMAC(secrets, dataKey)); err != nil {
		return err
	}
	return writeFile(path, secrets, ef.recipients, dataKey, c, ef.wrappedDataKey, writeMigration)
}

func decryptFile(path string, configured []string) (*DecryptResult, error) {
	if err := ValidateRecipients(configured); err != nil {
		return nil, err
	}
	result, err := readFile(path)
	if err != nil {
		return nil, err
	}
	if !sameRecipientSets(result.Recipients, configured) {
		return nil, refusef("%s records recipients %s but the configuration lists %s. %s",
			path, describe(result.Recipients), describe(configured), RepairAdvice(result.Recipients, configured))
	}
	return result, nil
}

func RepairAdvice(recorded, configured []string) string {
	extra := notIn(recorded, configured)
	if len(extra) == 0 {
		return "Run: kint-vault rotate --all"
	}
	var keep, drop []string
	for _, r := range extra {
		keep = append(keep, "kint-vault add-recipient "+r)
		drop = append(drop, "kint-vault remove-recipient "+r)
	}
	return fmt.Sprintf("To keep %s, run: %s. To complete a revocation of them, run: %s",
		describe(extra), strings.Join(keep, "; "), strings.Join(drop, "; "))
}

func notIn(candidates, set []string) []string {
	var out []string
	for _, c := range candidates {
		if !contains(set, c) {
			out = append(out, c)
		}
	}
	return out
}

func ownRecipient(identities []age.Identity) (string, error) {
	for _, id := range identities {
		if x, ok := id.(*age.X25519Identity); ok {
			return x.Recipient().String(), nil
		}
	}
	return "", fmt.Errorf("no X25519 identity available")
}

func ReadEncryptedFile(path string, configured []string) (map[string]string, error) {
	result, err := decryptFile(path, configured)
	if err != nil {
		return nil, err
	}
	return result.Secrets, nil
}

func DecryptForUpdate(path string, configured []string) (*DecryptResult, error) {
	return decryptFile(path, configured)
}

func DecryptForRekey(path string) (*DecryptResult, error) {
	return readFile(path)
}

func InspectFile(path string) (*Audit, error) {
	ef, dataKey, c, secrets, err := openFile(path)
	if err != nil {
		return nil, err
	}
	audit := &Audit{
		Recipients:  ef.recipients,
		SecretCount: len(secrets),
		Version:     ef.version,
	}
	if ef.version == FormatVersion {
		audit.Integrity = verifyMAC(path, ef, c, dataKey, computeMAC(secrets, ef.recipients, ef.version, dataKey))
	}
	return audit, nil
}

func RecordedVersion(path string) (string, error) {
	ef, err := recordedFile(path)
	if err != nil {
		return "", err
	}
	return ef.version, nil
}

func recordedFile(path string) (*encryptedFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ef, err := parseFile(string(data))
	if err != nil {
		return nil, integrityf("%s cannot be read as an encrypted file: %v", path, err)
	}
	return ef, nil
}

// RecordedRecipients reads the recipient lines without decrypting, so a caller
// outside the recipient set can still see who a file claims to serve.
func RecordedRecipients(path string) ([]string, error) {
	ef, err := recordedFile(path)
	if err != nil {
		return nil, err
	}
	return ef.recipients, nil
}

func GuardVersion(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	ef, err := recordedFile(path)
	if err != nil {
		return err
	}
	return checkVersion(path, ef.version)
}

func GuardWidening(path string, configured []string) error {
	if err := ValidateRecipients(configured); err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	ef, err := recordedFile(path)
	if err != nil {
		return err
	}
	added := notIn(configured, ef.recipients)
	if len(added) == 0 {
		return nil
	}
	return refusef("%s does not serve %s, and a routine write never widens who can read a file. %s",
		path, describe(added), RepairAdvice(ef.recipients, configured))
}

func GuardNarrowing(path string, recorded, configured []string) error {
	dropped := notIn(recorded, configured)
	if len(dropped) == 0 {
		return nil
	}
	return refusef("%s records %s, which the configuration does not list, so re-keying it to the configured recipients would revoke that access as a side effect. %s",
		path, describe(dropped), RepairAdvice(recorded, configured))
}

func contains(set []string, value string) bool {
	for _, s := range set {
		if s == value {
			return true
		}
	}
	return false
}

func sameRecipients(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameRecipientSets(a, b []string) bool {
	sortedA := append([]string(nil), a...)
	sortedB := append([]string(nil), b...)
	sort.Strings(sortedA)
	sort.Strings(sortedB)
	return sameRecipients(sortedA, sortedB)
}

func describe(recipients []string) string {
	if len(recipients) == 0 {
		return "nobody"
	}
	return strings.Join(recipients, ", ")
}

func parseFile(content string) (*encryptedFile, error) {
	ef := &encryptedFile{
		values: make(map[string]string),
	}
	recipients := make(map[int]string)

	for number, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "#") {
			continue
		}

		idx := strings.Index(line, "=")
		if idx < 0 {
			return nil, fmt.Errorf("line %d carries no separator: %q", number+1, line)
		}
		key := line[:idx]
		value := line[idx+1:]

		if !strings.HasPrefix(key, metaPrefix) {
			if _, duplicate := ef.values[key]; duplicate {
				return nil, fmt.Errorf("line %d repeats key %q", number+1, key)
			}
			ef.values[key] = value
			continue
		}

		metaKey := key[len(metaPrefix):]
		switch {
		case recipientIndexRe.MatchString(metaKey):
			index, err := strconv.Atoi(recipientIndexRe.FindStringSubmatch(metaKey)[1])
			if err != nil {
				return nil, fmt.Errorf("line %d records recipient index %q, which is not a usable number", number+1, metaKey)
			}
			if _, duplicate := recipients[index]; duplicate {
				return nil, fmt.Errorf("line %d repeats recipient index %d", number+1, index)
			}
			recipients[index] = strings.TrimSpace(value)
		case metaKey == dataKeyKey:
			ef.wrappedDataKey = unescapeLine(value)
		case metaKey == macKey:
			ef.mac = value
		case metaKey == versionKey:
			ef.version = value
		default:
			return nil, fmt.Errorf("line %d carries unknown metadata key %q", number+1, key)
		}
	}

	indices := make([]int, 0, len(recipients))
	for index := range recipients {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	for position, index := range indices {
		if position != index {
			return nil, fmt.Errorf("recipient indices are not contiguous from zero: %v", indices)
		}
		ef.recipients = append(ef.recipients, recipients[index])
	}

	if ef.wrappedDataKey == "" {
		return nil, fmt.Errorf("no encrypted data key found in file")
	}

	return ef, nil
}

func wrapDataKey(dataKey []byte, recipientKeys []string) (string, error) {
	var recipients []age.Recipient
	for _, pk := range recipientKeys {
		r, err := age.ParseX25519Recipient(pk)
		if err != nil {
			return "", refusef("invalid recipient %s: %v", pk, err)
		}
		recipients = append(recipients, r)
	}

	var buf bytes.Buffer
	armorWriter := armor.NewWriter(&buf)
	w, err := age.Encrypt(armorWriter, recipients...)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(dataKey); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	if err := armorWriter.Close(); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func unwrapDataKey(wrappedKey string, identities []age.Identity) ([]byte, error) {
	reader := armor.NewReader(strings.NewReader(wrappedKey))
	decrypted, err := age.Decrypt(reader, identities...)
	if err != nil {
		return nil, err
	}

	return io.ReadAll(decrypted)
}

func loadIdentities() ([]age.Identity, error) {
	if keyData := os.Getenv("SOPS_AGE_KEY"); keyData != "" {
		identities, err := age.ParseIdentities(strings.NewReader(keyData))
		if err != nil {
			return nil, fmt.Errorf("SOPS_AGE_KEY holds no usable age key material (%v).\nUnset it and let the key file be used instead: unset SOPS_AGE_KEY", err)
		}
		return identities, nil
	}
	keyFile := config.AgeKeyFile()
	f, err := os.Open(keyFile)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("there is no age key at %s, so nothing can be unwrapped.\nGenerate one: kint-vault init", keyFile)
	}
	if os.IsPermission(err) {
		return nil, fmt.Errorf("the age key at %s exists but this process may not read it.\nRestore its permissions: chmod 600 %s", keyFile, keyFile)
	}
	if err != nil {
		return nil, fmt.Errorf("the age key at %s cannot be opened: %v", keyFile, err)
	}
	defer f.Close()
	identities, err := age.ParseIdentities(f)
	if err != nil {
		return nil, fmt.Errorf("%s holds no usable age key material (%v).\nMove it aside and generate a new key: mv %s %s.invalid && kint-vault init", keyFile, err, keyFile, keyFile)
	}
	return identities, nil
}

func escapeLine(s string) string {
	return strings.ReplaceAll(s, "\n", "\\n")
}

func unescapeLine(s string) string {
	return strings.ReplaceAll(s, "\\n", "\n")
}
