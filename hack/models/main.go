// models makes the model apps from the model files, catalog/models/*.yaml (make models): the chart
// charts/<model> of each model with a profile that has passed its test, or that the file offers before it
// (offerUntested), with its list for hack/vendor and its
// lines in catalog/levels.yaml and catalog/import-config.yaml.
//
//	models                          makes them, and lists the profiles that are in no app, and why
//	models -try <dir> [model]...    makes the apps with the profiles that wait for a test too, into a
//	                                directory of its own, to test them; the catalog never has these
//	models -requests                prints what the engine is to be asked, for check-engine.py
//	models -apis [-engine <name>]   prints the models to ask through the gateway, for check-apis.sh: those that vllm
//	                                runs, or llama-cpp
//	models -sizes <model>...        prints the sizes of models that run on processors, for measure-cpu.py
//
// It removes no chart: one that has lost its last tested profile, as after a change of charts/vllm, is an
// error, to be tested again or to be deleted by hand.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/petasus-ai/kaas-app-catalog/internal/icons"
	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

// dynamoChart is the chart with Dynamo's image, which has a vLLM of its own.
const dynamoChart = "dynamo-model"

func main() {
	try := flag.String("try", "", "a directory for the apps with untested profiles")
	requests := flag.Bool("requests", false, "print what the engine is to be asked")
	version := flag.String("version", "", "with -requests, the version of the engine in the image of another chart, dynamo-model")
	apis := flag.Bool("apis", false, "print the models to ask through the gateway")
	engine := flag.String("engine", models.Engine, "with -apis, the engine that runs them: vllm or llama-cpp")
	sizes := flag.Bool("sizes", false, "print the sizes of the models named, to measure them")
	flag.Parse()
	var err error
	switch {
	case *requests:
		err = printRequests(*version)
	case *apis:
		err = printAPIRequests(*engine)
	case *sizes:
		err = printSizes(flag.Args())
	case *try != "":
		err = tryApps(*try, flag.Args())
	default:
		err = makeApps()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func printRequests(version string) error {
	all, err := models.Load(".")
	if err != nil {
		return err
	}
	on, err := models.EngineChart(".")
	if err != nil {
		return err
	}
	asked := models.EngineRequests(all)
	if version == "" {
		version = on.EngineVersion
	} else {
		first, err := models.FirstModel(".", dynamoChart)
		if err != nil {
			return err
		}
		asked = append(asked, first)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]interface{}{
		"engine": models.Engine, "version": version, "requests": asked})
}

func printAPIRequests(engine string) error {
	all, err := models.Load(".")
	if err != nil {
		return err
	}
	on, err := models.EngineChart(".")
	if err != nil {
		return err
	}
	gateway, err := models.GatewayImage(".")
	if err != nil {
		return err
	}
	version, asked := on.EngineVersion, models.APIRequests(all)
	switch engine {
	case models.Engine:
	case models.CPUEngine:
		version, asked = on.CPU.EngineVersion, models.CPURequests(all)
	default:
		return fmt.Errorf("-engine is %s or %s, not %q", models.Engine, models.CPUEngine, engine)
	}
	fmt.Println(engine, version, gateway)
	lines := json.NewEncoder(os.Stdout)
	for _, r := range asked {
		if err := lines.Encode(r); err != nil {
			return err
		}
	}
	return nil
}

func printSizes(names []string) error {
	on, err := models.EngineChart(".")
	if err != nil {
		return err
	}
	lines := json.NewEncoder(os.Stdout)
	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(filepath.FromSlash(models.Dir), name+".yaml"))
		if err != nil {
			return err
		}
		sizes, err := models.SizesOf(text, on)
		if err != nil {
			return err
		}
		if err := lines.Encode(sizes); err != nil {
			return err
		}
	}
	return nil
}

func makeApps() error {
	made, err := models.Make(".")
	if err != nil {
		return err
	}
	lost, err := made.Lost(".")
	if err != nil {
		return err
	}
	for _, l := range made.Left {
		fmt.Println("not in an app:", l)
	}
	for _, name := range made.Unasked {
		fmt.Printf("%s has no table of APIs: run make check-apis where Docker is\n", name)
	}
	if len(lost) > 0 {
		return fmt.Errorf("no profile of %s has a test that counts now: test it again, or delete charts/<model>", strings.Join(lost, ", "))
	}
	// A file that charts/vllm has no more must not stay in a copy.
	for _, name := range made.Charts {
		if err := os.RemoveAll(filepath.Join("charts", name)); err != nil {
			return err
		}
	}
	if err := write(".", made.Files); err != nil {
		return err
	}
	fmt.Printf("%d model apps: %s\n", len(made.Charts), strings.Join(made.Charts, ", "))
	return nil
}

func tryApps(dir string, names []string) error {
	in, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	charts, err := filepath.Abs("charts")
	if err != nil {
		return err
	}
	if in == charts || strings.HasPrefix(in, charts+string(filepath.Separator)) {
		return errors.New("charts/ is for the catalog's apps")
	}
	all, err := models.Load(".")
	if err != nil {
		return err
	}
	on, err := models.EngineChart(".")
	if err != nil {
		return err
	}
	left := map[string]bool{}
	for _, n := range names {
		left[n] = true
	}
	for _, m := range all {
		if len(names) > 0 && !left[m.Name] {
			continue
		}
		delete(left, m.Name)
		options := m.Options(on)
		for i := range options {
			if options[i].Why != "" && options[i].Profile.Unavailable == "" {
				options[i].Offer()
			}
		}
		icon, err := icons.URI(".", "models", m.Icon)
		if err != nil {
			return err
		}
		files, err := m.App(".", on, options, icon)
		if err != nil {
			return err
		}
		if err := write(filepath.Join(dir, m.Name), files); err != nil {
			return err
		}
		fmt.Println(filepath.Join(dir, m.Name))
	}
	for n := range left {
		return fmt.Errorf("there is no %s/%s.yaml", models.Dir, n)
	}
	return nil
}

func write(root string, files map[string]string) error {
	for _, name := range models.Paths(files) {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(files[name]), 0o644); err != nil {
			return err
		}
	}
	return nil
}
