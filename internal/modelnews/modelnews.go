// Package modelnews asks Hugging Face what is new for the catalog's models: the models that their makers have
// published since, and the files of a model that differ from those of the commit the catalog has (hack/model-news).
package modelnews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

// Window is how far back a new model is looked for. What was named before is not named again, so it only has to be
// longer than the watch may stand still.
const Window = 90 * 24 * time.Hour

// Known is a model of the catalog.
type Known struct {
	ID, Revision string
	// File is the one file that the catalog takes of it, for a model on processors. Empty: all.
	File string
}

// KnownOf are the repositories to ask about: those whose makers may have new models, and those whose files may
// change. A file for processors is often packed by another than the maker, whose models are no news: it is among the
// makers' only where the catalog has the model in no other form.
func KnownOf(all []*models.Model) (makers, files []Known) {
	for _, m := range all {
		if m.Source.ID != "" {
			k := Known{ID: m.Source.ID, Revision: m.Source.Revision}
			makers, files = append(makers, k), append(files, k)
		}
		if m.CPU != nil {
			k := Known{ID: m.CPU.Source.ID, Revision: m.CPU.Source.Revision, File: m.CPU.Source.File}
			files = append(files, k)
			if m.Source.ID == "" {
				makers = append(makers, k)
			}
		}
	}
	return makers, files
}

// Hub is Hugging Face.
type Hub struct {
	// API is its address, https://huggingface.co.
	API    string
	Client *http.Client
}

// New is a model that the catalog does not have.
type New struct {
	ID            string
	Created       time.Time
	Task          string
	License       string
	Architectures []string
	Parameters    int64
	Gated         bool
}

// Changed is a model of the catalog whose files are others now.
type Changed struct {
	Known
	Now   string
	Files []string
}

// The news have a mark for each thing they name, by which the next look knows it.
var mark = regexp.MustCompile(`<!-- named: (\S+) -->`)

// Named are the things that the texts have marks for.
func Named(texts []string) map[string]bool {
	out := map[string]bool{}
	for _, t := range texts {
		for _, m := range mark.FindAllStringSubmatch(t, -1) {
			out[m[1]] = true
		}
	}
	return out
}

// tasks are those of the apps: a model to chat with, or one that makes embeddings. A model whose maker names no
// task is looked at too.
var tasks = []string{"", "text-generation", "image-text-to-text", "any-to-any", "feature-extraction", "sentence-similarity", "text-ranking"}

type listed struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	Task      string    `json:"pipeline_tag"`
	Tags      []string  `json:"tags"`
	Private   bool      `json:"private"`
}

// another says whether the model is one of its own, and not a smaller or otherwise packed copy of another.
func (l listed) another() bool {
	for _, t := range l.Tags {
		if t == "gguf" || t == "mlx" || strings.HasPrefix(t, "base_model:quantized:") || strings.HasPrefix(t, "base_model:adapter:") {
			return false
		}
	}
	return !l.Private && slices.Contains(tasks, l.Task)
}

// NewModels are those the makers of the known models have published since, the newest first, without what was named.
func (h Hub) NewModels(ctx context.Context, known []Known, since time.Time, named map[string]bool) ([]New, error) {
	makers, have := map[string]bool{}, map[string]bool{}
	var out []New
	var errs []error
	for _, k := range known {
		maker, _, ok := strings.Cut(k.ID, "/")
		if !ok || maker == "" {
			// Without an author Hugging Face gives the models of everybody.
			errs = append(errs, fmt.Errorf("the model %q names no maker", k.ID))
			continue
		}
		makers[maker], have[k.ID] = true, true
	}
	for maker := range makers {
		var list []listed
		q := url.Values{"author": {maker}, "sort": {"createdAt"}, "direction": {"-1"}, "limit": {"100"}}
		if err := h.get(ctx, "/api/models?"+q.Encode(), &list); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", maker, err))
			continue
		}
		for _, l := range list {
			if l.CreatedAt.Before(since) || have[l.ID] || named[l.ID] || !l.another() {
				continue
			}
			n, err := h.look(ctx, l)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", l.ID, err))
				continue
			}
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Created.Equal(out[j].Created) {
			return out[i].Created.After(out[j].Created)
		}
		return out[i].ID < out[j].ID
	})
	return out, errors.Join(errs...)
}

func (h Hub) look(ctx context.Context, l listed) (New, error) {
	var d struct {
		Gated  interface{} `json:"gated"`
		Config struct {
			Architectures []string `json:"architectures"`
		} `json:"config"`
		Safetensors struct {
			Total int64 `json:"total"`
		} `json:"safetensors"`
	}
	if err := h.get(ctx, "/api/models/"+l.ID, &d); err != nil {
		return New{}, err
	}
	n := New{ID: l.ID, Created: l.CreatedAt, Task: l.Task, Architectures: d.Config.Architectures, Parameters: d.Safetensors.Total}
	// It is false, or how the maker lets people in: "auto" or "manual".
	n.Gated = d.Gated != nil && d.Gated != false
	for _, t := range l.Tags {
		if license, ok := strings.CutPrefix(t, "license:"); ok {
			n.License = license
		}
	}
	return n, nil
}

// unused are the files that no app reads: a change of them alone is no news.
var unused = []string{"README.md", ".gitattributes"}

// ChangedModels are the known models whose files are not those of their commit, without what was named.
func (h Hub) ChangedModels(ctx context.Context, known []Known, named map[string]bool) ([]Changed, error) {
	var out []Changed
	var errs []error
	for _, k := range known {
		c, err := h.compare(ctx, k)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k.ID, err))
		} else if len(c.Files) > 0 && !named[c.key()] {
			out = append(out, c)
		}
	}
	return out, errors.Join(errs...)
}

func (c Changed) key() string { return c.ID + "@" + c.Now }

func (h Hub) compare(ctx context.Context, k Known) (Changed, error) {
	var d struct {
		SHA string `json:"sha"`
	}
	if err := h.get(ctx, "/api/models/"+k.ID, &d); err != nil {
		return Changed{}, err
	}
	c := Changed{Known: k, Now: d.SHA}
	if d.SHA == k.Revision {
		return c, nil
	}
	before, err := h.files(ctx, k.ID, k.Revision)
	if err != nil {
		return c, err
	}
	now, err := h.files(ctx, k.ID, d.SHA)
	if err != nil {
		return c, err
	}
	for name, oid := range now {
		if before[name] != oid && !slices.Contains(unused, name) {
			c.Files = append(c.Files, name)
		}
	}
	for name := range before {
		if _, ok := now[name]; !ok && !slices.Contains(unused, name) {
			c.Files = append(c.Files, name+" (gone)")
		}
	}
	if k.File != "" {
		c.Files = slices.DeleteFunc(c.Files, func(name string) bool { return strings.TrimSuffix(name, " (gone)") != k.File })
	}
	sort.Strings(c.Files)
	return c, nil
}

func (h Hub) files(ctx context.Context, id, revision string) (map[string]string, error) {
	var list []struct{ Type, OID, Path string }
	// One page has 1,000 files, more than a model of the catalog.
	if err := h.get(ctx, "/api/models/"+id+"/tree/"+url.PathEscape(revision)+"?recursive=true", &list); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range list {
		if f.Type == "file" {
			out[f.Path] = f.OID
		}
	}
	return out, nil
}

func (h Hub) get(ctx context.Context, path string, into interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.API+path, nil)
	if err != nil {
		return err
	}
	res, err := h.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Hugging Face answers %s to %s", res.Status, path)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// Write is the text of an issue, empty without news. runs says whether the catalog's engine knows an architecture.
func Write(news []New, changed []Changed, engine string, runs func(architecture string) bool) string {
	if len(news)+len(changed) == 0 {
		return ""
	}
	var b strings.Builder
	if len(news) > 0 {
		b.WriteString("## New models\n\nOf the makers whose models the catalog has. To add one: docs/authoring-models.md.\n\n")
		b.WriteString("| Model | Since | For | License | Parameters | " + engine + " knows it |\n|---|---|---|---|---|---|\n")
		for _, n := range news {
			known := "no"
			if slices.ContainsFunc(n.Architectures, runs) {
				known = "yes"
			} else if len(n.Architectures) == 0 {
				known = "not said"
			}
			license := orNotSaid(n.License)
			if n.Gated {
				license += ", to be agreed to"
			}
			fmt.Fprintf(&b, "| [%s](https://huggingface.co/%[1]s) <!-- named: %[1]s --> | %s | %s | %s | %s | %s |\n",
				n.ID, n.Created.Format(time.DateOnly), orNotSaid(n.Task), cell(license), parameters(n.Parameters), known)
		}
	}
	if len(changed) > 0 {
		if len(news) > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## Changed models\n\nTheir apps go on with the commit in catalog/models. A new one there needs `make check-engine`, and its tests again.\n\n")
		for _, c := range changed {
			files := c.Files
			more := ""
			if len(files) > 10 {
				files, more = files[:10], fmt.Sprintf(" and %d more", len(c.Files)-10)
			}
			fmt.Fprintf(&b, "- [%s](https://huggingface.co/%[1]s/commits/main) is at `%.12s`, the catalog at `%.12s`: `%s`%s <!-- named: %s -->\n",
				c.ID, c.Now, c.Revision, strings.Join(files, "`, `"), more, c.key())
		}
	}
	return b.String()
}

func orNotSaid(s string) string {
	if s == "" {
		return "not said"
	}
	return cell(s)
}

// cell keeps a maker's text within its cell.
func cell(s string) string {
	return strings.NewReplacer("|", "/", "\n", " ", "<", "", "`", "").Replace(s)
}

func parameters(n int64) string {
	switch {
	case n == 0:
		return "not said"
	case n < 1e9:
		return fmt.Sprintf("%.0f M", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f B", float64(n)/1e9)
}
