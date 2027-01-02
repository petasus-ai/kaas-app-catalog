package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/publish"
)

// The workflow Publish runs after the merge, where a chart without a usable icon or a template without its chart would stop it.
func TestTheCatalogCanBePublished(t *testing.T) {
	t.Parallel()
	public, private, err := feed.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	key, err := feed.ParsePrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := feed.ParseKeys(public)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	server := httptest.NewServer(http.FileServer(http.Dir(out)))
	defer server.Close()
	now := time.Now()
	r, err := (&publish.Builder{Root: root, Out: out, Address: server.URL, CommitTime: now, Now: now, Key: key}).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c := load(t); len(r.Charts) != len(c.Charts) || len(r.Templates) != len(c.Templates) {
		t.Errorf("published %d charts and %d templates, and the catalog has %d and %d", len(r.Charts), len(r.Templates), len(c.Charts), len(c.Templates))
	}
	client, err := feed.NewClient(server.URL, keys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publish.Verify(context.Background(), client); err != nil {
		t.Error(err)
	}
}
