// model-news writes what is new on Hugging Face for the catalog's models, as the text of an issue
// (.github/workflows/model-news.yml, and make model-news): the new models of their makers, and changed files of the
// models themselves.
//
//	model-news [-before <file>] [-out <file>]
//
// -before has the issues there are, as gh issue list --json body prints them: what they name is no news. Without
// news the text is empty. Where Hugging Face fails for one model, the rest is written, and it fails at the end.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"time"

	"github.com/petasus-ai/kaas-app-catalog/internal/modelnews"
	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

func main() {
	before := flag.String("before", "", "a file with the issues there are")
	out := flag.String("out", "", "the file to write, instead of the terminal")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *before, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, before, out string) error {
	var texts []string
	if before != "" {
		data, err := os.ReadFile(before)
		if err != nil {
			return err
		}
		var issues []struct{ Body string }
		if err := json.Unmarshal(data, &issues); err != nil {
			return fmt.Errorf("%s: %w", before, err)
		}
		for _, i := range issues {
			texts = append(texts, i.Body)
		}
	}
	all, err := models.Load(".")
	if err != nil {
		return err
	}
	var known []modelnews.Known
	for _, m := range all {
		known = append(known, modelnews.Known{ID: m.Source.ID, Revision: m.Source.Revision})
	}
	on, err := models.EngineChart(".")
	if err != nil {
		return err
	}
	engine, err := models.LoadEngine(".", models.Engine, on.EngineVersion)
	if err != nil {
		return err
	}
	runs := func(architecture string) bool { return slices.Contains(engine.Knows.Architectures, architecture) }

	hub := modelnews.Hub{API: "https://huggingface.co", Client: &http.Client{Timeout: time.Minute}}
	named := modelnews.Named(texts)
	news, newErr := hub.NewModels(ctx, known, time.Now().Add(-modelnews.Window), named)
	changed, changedErr := hub.ChangedModels(ctx, known, named)
	text := modelnews.Write(news, changed, "vLLM "+on.EngineVersion, runs)
	if out == "" {
		fmt.Print(text)
	} else if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
		return err
	}
	if newErr != nil {
		return newErr
	}
	return changedErr
}
