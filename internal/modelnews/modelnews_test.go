package modelnews

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

func hub(t *testing.T, answers map[string]string) Hub {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Path
		if a := r.URL.Query().Get("author"); a != "" {
			key += "?" + a
		}
		text, ok := answers[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, text)
	}))
	t.Cleanup(s.Close)
	return Hub{API: s.URL, Client: s.Client()}
}

func TestNewModels(t *testing.T) {
	t.Parallel()
	entry := func(id, created, task, tags string) string {
		return fmt.Sprintf(`{"id":%q,"createdAt":%q,"pipeline_tag":%q,"tags":[%s]}`, id, created, task, tags)
	}
	h := hub(t, map[string]string{
		"/api/models?o": "[" + strings.Join([]string{
			entry("o/new", "2027-01-01T00:00:00.000Z", "text-generation", `"license:apache-2.0"`),
			entry("o/new-FP8", "2027-01-01T00:00:00.000Z", "text-generation", `"base_model:quantized:o/new"`),
			entry("o/new-GGUF", "2027-01-01T00:00:00.000Z", "text-generation", `"gguf"`),
			entry("o/draws", "2027-01-01T00:00:00.000Z", "text-to-image", ``),
			entry("o/named", "2027-01-01T00:00:00.000Z", "text-generation", ``),
			entry("o/have", "2027-01-01T00:00:00.000Z", "text-generation", ``),
			entry("o/old", "2026-01-01T00:00:00.000Z", "text-generation", ``),
		}, ",") + "]",
		"/api/models/o/new": `{"gated":"manual","config":{"architectures":["A"]},"safetensors":{"total":56823261843}}`,
	})
	known := []Known{{ID: "o/have"}, {ID: "gone/x"}}
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	news, err := h.NewModels(context.Background(), known, since, map[string]bool{"o/named": true})
	if err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("a maker that Hugging Face does not answer for gave %v", err)
	}
	if len(news) != 1 || news[0].ID != "o/new" || !news[0].Gated || news[0].License != "apache-2.0" {
		t.Fatalf("got %+v", news)
	}
	text := Write(news, nil, "vLLM 1", func(a string) bool { return a == "A" })
	if !strings.Contains(text, "| text-generation | apache-2.0, to be agreed to | 56.8 B | yes |") {
		t.Errorf("got\n%s", text)
	}
	// The next look knows it by the issue.
	if news, _ := h.NewModels(context.Background(), known, since, Named([]string{text, "<!-- named: o/named -->"})); len(news) != 0 {
		t.Errorf("named twice: %+v", news)
	}
}

func TestChangedModels(t *testing.T) {
	t.Parallel()
	file := func(path, oid string) string { return fmt.Sprintf(`{"type":"file","path":%q,"oid":%q}`, path, oid) }
	h := hub(t, map[string]string{
		"/api/models/o/same":         `{"sha":"a"}`,
		"/api/models/o/card":         `{"sha":"b"}`,
		"/api/models/o/card/tree/a":  "[" + file("README.md", "1") + "," + file("w", "1") + "]",
		"/api/models/o/card/tree/b":  "[" + file("README.md", "2") + "," + file("w", "1") + "]",
		"/api/models/o/moved":        `{"sha":"b"}`,
		"/api/models/o/moved/tree/a": "[" + file("w", "1") + "," + file("old", "1") + "]",
		"/api/models/o/moved/tree/b": "[" + file("w", "2") + "," + file("new", "1") + "]",
	})
	known := []Known{{ID: "o/same", Revision: "a"}, {ID: "o/card", Revision: "a"}, {ID: "o/moved", Revision: "a"}}
	changed, err := h.ChangedModels(context.Background(), known, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0].ID != "o/moved" || strings.Join(changed[0].Files, ",") != "new,old (gone),w" {
		t.Fatalf("got %+v", changed)
	}
	text := Write(nil, changed, "vLLM 1", nil)
	if again, _ := h.ChangedModels(context.Background(), known, Named([]string{text})); len(again) != 0 {
		t.Errorf("named twice: %+v", again)
	}
	if Write(nil, nil, "", nil) != "" {
		t.Error("no news has a text")
	}
}

// Without an author Hugging Face gives the models of everybody, and they were all in an issue once.
func TestAModelWithoutAMakerAsksForNobodysModels(t *testing.T) {
	t.Parallel()
	h := hub(t, map[string]string{"/api/models": `[{"id":"x/any","createdAt":"2027-01-01T00:00:00.000Z"}]`, "/api/models/x/any": `{}`})
	news, err := h.NewModels(context.Background(), []Known{{}}, time.Time{}, nil)
	if err == nil || len(news) != 0 {
		t.Errorf("got %+v and the error %v", news, err)
	}
}

func TestEveryModelOfTheCatalogIsAskedAbout(t *testing.T) {
	t.Parallel()
	all, err := models.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	makers, files := KnownOf(all)
	if len(makers) != len(all) || len(files) < len(all) {
		t.Errorf("%d models have %d makers and %d repositories", len(all), len(makers), len(files))
	}
	for _, k := range slices.Concat(makers, files) {
		if maker, name, _ := strings.Cut(k.ID, "/"); maker == "" || name == "" || k.Revision == "" {
			t.Errorf("%+v is no repository at a commit", k)
		}
	}
}

func TestOnlyTheFileForProcessorsCounts(t *testing.T) {
	t.Parallel()
	h := hub(t, map[string]string{
		"/api/models/o/m":        `{"sha":"b"}`,
		"/api/models/o/m/tree/a": `[{"type":"file","oid":"1","path":"q4.gguf"},{"type":"file","oid":"1","path":"q8.gguf"}]`,
		"/api/models/o/m/tree/b": `[{"type":"file","oid":"1","path":"q4.gguf"},{"type":"file","oid":"2","path":"q8.gguf"}]`,
	})
	for file, want := range map[string]int{"q4.gguf": 0, "q8.gguf": 1, "": 1} {
		changed, err := h.ChangedModels(context.Background(), []Known{{ID: "o/m", Revision: "a", File: file}}, nil)
		if err != nil || len(changed) != want {
			t.Errorf("%q gave %+v and the error %v", file, changed, err)
		}
	}
}
