package feed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := ParseKeys(public)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParsePrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return keys[0], key
}

func sample() *List {
	return &List{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC),
		Commit:        "abc",
		Index:         File{Path: "index-1.yaml", SHA256: "1", Size: 1},
		Meta:          File{Path: "meta-2.tgz", SHA256: "2", Size: 2},
		Templates: []Template{{Name: "shop", Version: "1.0.0", Level: "minimal", Requires: []string{"gpu"},
			Apps: []App{{Chart: "db", Version: "1.0.1"}}, File: File{Path: "templates/shop <&>.yaml", SHA256: "3", Size: 3}}},
	}
}

func TestAListIsReadAsItWasSigned(t *testing.T) {
	t.Parallel()
	public, key := newKey(t)
	other, _ := newKey(t)
	data, err := sample().Sign(key)
	if err != nil {
		t.Fatal(err)
	}
	// The program knows two keys while one takes the other's place.
	got, err := Read(data, []ed25519.PublicKey{other, public})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, sample()) {
		t.Errorf("read %+v", got)
	}
}

func TestAListOfAnotherKeyOrWithAChangeIsRefused(t *testing.T) {
	t.Parallel()
	public, key := newKey(t)
	other, _ := newKey(t)
	data, err := sample().Sign(key)
	if err != nil {
		t.Fatal(err)
	}
	for name, try := range map[string]struct {
		data []byte
		key  ed25519.PublicKey
	}{
		"another key":    {data, other},
		"another commit": {bytes.Replace(data, []byte(`"abc"`), []byte(`"abd"`), 1), public},
		"a second list":  {bytes.Replace(data, []byte(`"signatures"`), []byte(`"signed": {"schemaVersion": 1}, "signatures"`), 1), public},
		"no signature":   {[]byte(`{"signed": {"schemaVersion": 1}}`), public},
	} {
		if bytes.Equal(try.data, data) && name != "another key" {
			t.Fatalf("%s changes nothing", name)
		}
		if _, err := Read(try.data, []ed25519.PublicKey{try.key}); !errors.Is(err, ErrSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAListOfAnotherSchemaIsRefused(t *testing.T) {
	t.Parallel()
	public, key := newKey(t)
	list := sample()
	list.SchemaVersion = 2
	data, err := list.Sign(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Read(data, []ed25519.PublicKey{public}); err == nil || !strings.Contains(err.Error(), "schema 2") {
		t.Errorf("got %v", err)
	}
}

func TestTheProgramsHaveAKey(t *testing.T) {
	t.Parallel()
	if _, err := Keys(); err != nil {
		t.Fatal(err)
	}
	if _, private, err := NewKey(); err != nil {
		t.Fatal(err)
	} else if _, err := ParseKeys(private); err == nil {
		t.Error("a private key passes for a public one")
	}
}

func TestTheClientAsksAgainAndChecksWhatItGets(t *testing.T) {
	t.Parallel()
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/at/v1/busy":
			if asked++; asked < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Write([]byte("here"))
		case "/at/v1/other":
			w.Write([]byte("something else"))
		case "/at/v1/away":
			http.Redirect(w, r, "http://catalog.example/v1/away", http.StatusMovedPermanently)
		case "/at/v1/moved":
			http.Redirect(w, r, "/at/v1/busy", http.StatusMovedPermanently)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c, err := NewClient(server.URL+"/at/", nil)
	if err != nil {
		t.Fatal(err)
	}
	c.Wait = time.Millisecond
	ctx := context.Background()
	for _, path := range []string{"busy", "moved"} {
		if data, err := c.File(ctx, FileOf(path, []byte("here"))); err != nil || string(data) != "here" {
			t.Errorf("%s: %q, %v", path, data, err)
		}
	}
	if _, err := c.File(ctx, FileOf("other", []byte("here"))); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("another content: %v", err)
	}
	if _, err := c.File(ctx, FileOf("away", []byte("here"))); err == nil || !strings.Contains(err.Error(), "not an https address") {
		t.Errorf("a redirect to http: %v", err)
	}
	if _, err := c.List(ctx); !errors.Is(err, ErrNotThere) {
		t.Errorf("no list: %v", err)
	}
	if _, err := NewClient("http://catalog.example", nil); err == nil {
		t.Error("an address without TLS passes")
	}
}

func TestAnIndexHasTheNewestVersionFirst(t *testing.T) {
	t.Parallel()
	const text = `{apiVersion: v1, entries: {db: [
  {name: db, version: 1.9.0, urls: [a], digest: x}, {name: db, version: 1.10.0, urls: [b], digest: y}]}}`
	index, err := ReadIndex([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	data, err := index.Write()
	if err != nil {
		t.Fatal(err)
	}
	if index, err = ReadIndex(data); err != nil || index.Entries["db"][0].Version != "1.10.0" || index.Get("db", "1.9.0") == nil {
		t.Errorf("%v\n%s", err, data)
	}
	if _, err := ReadIndex([]byte(strings.Replace(text, "digest: x", "digest: ''", 1))); err == nil {
		t.Error("a version without a digest passes")
	}
}
