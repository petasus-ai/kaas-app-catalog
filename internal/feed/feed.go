// Package feed is what the catalog publishes of itself for clusters to follow (docs/architecture/publishing.md): a Helm
// repository with every version of its charts, and a signed list, apps.json, of its stack templates and of the repository's
// index. hack/publish makes them, by internal/publish.
//
// The list alone is signed. It has the SHA-256 of each file it names, and the index has that of each chart, so who trusts
// the list can trust all of them, from whatever server they came.
package feed

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"time"
)

// Address is where the catalog is published.
const Address = "https://petasus-ai.github.io/kaas-catalog"

const (
	// ListPath is where the list is, from the address that the catalog is published at. A list of another schema goes into a
	// directory of its own, so that a cluster that does not know it goes on with this one.
	ListPath = "v1/apps.json"
	// ChartsPath is the directory of the Helm repository.
	ChartsPath = "charts"
	// SchemaVersion is the schema of List. A new field does not change it, and a field that goes or means another thing does.
	SchemaVersion = 1
)

// List is apps.json without its signature.
type List struct {
	SchemaVersion int `json:"schemaVersion"`
	// GeneratedAt grows with each list, so a cluster can refuse one that is older than what it has.
	GeneratedAt time.Time `json:"generatedAt"`
	// Commit is the commit of the repository that it was made of.
	Commit string `json:"commit"`
	// Index is the Helm repository's index.yaml, as it was with this list.
	Index File `json:"index"`
	// Meta is a package with levels.yaml, import-config.yaml and descriptions/. levels.yaml names the charts that the catalog has
	// now: the index keeps those that it once had.
	Meta File `json:"meta"`
	// Templates are the stack templates, each in its newest version.
	Templates []Template `json:"templates"`
	// Withdrawn are versions that went out and should not have: a cluster offers them no more (catalog/withdrawn.yaml).
	Withdrawn []Withdrawn `json:"withdrawn,omitempty"`
}

// Withdrawn is a version of a chart or of a stack template.
type Withdrawn struct {
	Chart    string `json:"chart,omitempty"`
	Template string `json:"template,omitempty"`
	Version  string `json:"version"`
	// Reason is for the log, and for who reads the list.
	Reason string `json:"reason"`
}

// IsWithdrawn says whether the list takes the version of the chart back.
func (l *List) IsWithdrawn(chart, version string) bool {
	for _, w := range l.Withdrawn {
		if w.Chart == chart && w.Chart != "" && w.Version == version {
			return true
		}
	}
	return false
}

// File is a published file. What is at a path never changes: a file with another content has another path.
type File struct {
	// Path is relative to the list, as the address that the catalog is published at may change.
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Template is a stack template of the list.
type Template struct {
	// Name is its spec.name, and Version its spec.version.
	Name    string `json:"name"`
	Version string `json:"version"`
	Level   string `json:"level"`
	// Requires is what the cluster must have (internal/requires).
	Requires []string `json:"requires"`
	// Apps are the charts that its tasks install.
	Apps []App `json:"apps"`
	File
}

// App is a chart in a version.
type App struct {
	Chart   string `json:"chart"`
	Version string `json:"version"`
}

// signedList is apps.json. The signature is in the same file as what it signs: two files would come from a cache in two ages.
type signedList struct {
	// Signed is signed as it stands in the file, byte by byte.
	Signed     json.RawMessage `json:"signed"`
	Signatures []signature     `json:"signatures"`
}

type signature struct {
	// Key names the key (KeyID).
	Key string `json:"key"`
	// Signature is the Ed25519 signature, in base64.
	Signature string `json:"signature"`
}

// ErrSignature says that no key of ours signed the list.
var ErrSignature = errors.New("the list is not signed with a key of the catalog")

// ErrNoList says that what is there is no list, such as the page of a proxy.
var ErrNoList = errors.New("the list cannot be read")

// ErrSchema says that the list is for a newer version of this program.
var ErrSchema = errors.New("the list has a schema that this program does not know")

// Sign writes the list as apps.json.
func (l *List) Sign(key ed25519.PrivateKey) ([]byte, error) {
	text, err := json.MarshalIndent(l, "  ", "  ")
	if err != nil {
		return nil, err
	}
	signatures, err := json.Marshal([]signature{{
		Key:       KeyID(key.Public().(ed25519.PublicKey)),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, text)),
	}})
	if err != nil {
		return nil, err
	}
	// Not by json.Marshal, which would change the spaces that are signed.
	return fmt.Appendf(nil, "{\n  \"signed\": %s,\n  \"signatures\": %s\n}\n", text, signatures), nil
}

// Read reads apps.json that one of the keys signed. Nothing of it is read before the signature is checked.
func Read(data []byte, keys []ed25519.PublicKey) (*List, error) {
	var file signedList
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoList, err)
	}
	if !signed(file, keys) {
		return nil, ErrSignature
	}
	var schema struct{ SchemaVersion int }
	if err := json.Unmarshal(file.Signed, &schema); err != nil {
		return nil, fmt.Errorf("the list cannot be read: %w", err)
	}
	if schema.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("%w: the schema %d, not %d", ErrSchema, schema.SchemaVersion, SchemaVersion)
	}
	list := &List{}
	if err := json.Unmarshal(file.Signed, list); err != nil {
		return nil, fmt.Errorf("the list cannot be read: %w", err)
	}
	return list, nil
}

func signed(file signedList, keys []ed25519.PublicKey) bool {
	for _, s := range file.Signatures {
		sig, err := base64.StdEncoding.DecodeString(s.Signature)
		if err != nil {
			continue
		}
		for _, key := range keys {
			if s.Key == KeyID(key) && ed25519.Verify(key, file.Signed, sig) {
				return true
			}
		}
	}
	return false
}

// FileOf is the file of the content at the path.
func FileOf(path string, data []byte) File {
	return File{Path: path, SHA256: Digest(data), Size: int64(len(data))}
}

// Digest is the SHA-256 of the data, in hexadecimal.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

//go:embed keys.pem
var keysPEM []byte

const (
	publicBlock  = "PUBLIC KEY"
	privateBlock = "PRIVATE KEY"
)

// Keys are the keys whose signature the catalog's programs take (keys.pem). With two of them one can take the other's place:
// first the clusters get a program that knows both, then the lists are signed with the new one.
func Keys() ([]ed25519.PublicKey, error) { return ParseKeys(keysPEM) }

// ParseKeys reads public keys in PEM.
func ParseKeys(data []byte) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		if block.Type != publicBlock {
			return nil, fmt.Errorf("a %s is among the public keys", block.Type)
		}
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		key, ok := parsed.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("a public key is a %T, not one of Ed25519", parsed)
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, errors.New("there is no public key")
	}
	return keys, nil
}

// ParsePrivateKey reads the key that signs, in PEM. Its errors say nothing of what it read.
func ParsePrivateKey(data []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(bytes.TrimSpace(data))
	if block == nil || block.Type != privateBlock {
		return nil, errors.New("the signing key is not a private key in PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("the signing key cannot be read")
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("the signing key is not one of Ed25519")
	}
	return key, nil
}

// NewKey makes a key, in PEM.
func NewKey() (public, private []byte, err error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: publicBlock, Bytes: pubDER}), pem.EncodeToMemory(&pem.Block{Type: privateBlock, Bytes: der}), nil
}

// KeyID is the name of a key in a signature.
func KeyID(key ed25519.PublicKey) string { return Digest(key)[:16] }
