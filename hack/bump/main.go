// bump makes what a new version of another's chart or image brings with it. Renovate moves the version, in
// hack/vendor/charts/<chart>.yaml, in charts/<chart>/values.yaml or in a stack template, and runs this before it
// commits (.github/renovate.json, postUpgradeTasks). By hand: change the version, then make bump.
//
// It compares the files with the last commit, and then
//
//   - sets url and sha256 of a chart of others, vendors it, and moves the images that the catalog names as it does;
//   - gives each chart that changed its appVersion and its next version, and those too that have a copy of it;
//   - gives each stack template that changed, or that installs such a chart, its next version, file and all, and
//     the README, the guides and the tests its new name;
//   - names the image that images/litellm makes of a new LiteLLM;
//   - makes the model apps, docs/apps.md and the lists of images again.
//
// What it cannot do it says at the end, after all it can, and then it fails: the pull request shows the message. A
// version that differs from the last commit's already is not raised again, so it may run twice.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/bump"
	"github.com/petasus-ai/kaas-app-catalog/internal/models"
	"github.com/petasus-ai/kaas-app-catalog/internal/vendored"
)

func main() {
	b := &bumper{raised: map[string]bump.Change{}, said: map[string][]bump.Change{}}
	if err := b.run(); err != nil {
		b.fail("", err)
	}
	if len(b.failed) > 0 {
		fmt.Fprintf(os.Stderr, "\nLeft to do by hand:\n%v\n", errors.Join(b.failed...))
		os.Exit(1)
	}
}

type bumper struct {
	lists map[string][]vendored.Subchart
	// raised are the charts with a new version, and said what is known to have changed in each.
	raised map[string]bump.Change
	said   map[string][]bump.Change
	failed []error
}

func (b *bumper) fail(what string, err error) {
	if what != "" {
		err = fmt.Errorf("- %s: %w", what, err)
	}
	b.failed = append(b.failed, err)
}

func (b *bumper) run() error {
	var err error
	if b.lists, err = vendored.Load("."); err != nil {
		return err
	}
	changed, err := changedFiles()
	if err != nil {
		return err
	}
	if slices.Contains(changed, litellmFile) {
		if err := litellm(); err != nil {
			b.fail(litellmFile, err)
		}
	}
	for chart := range b.lists {
		if slices.Contains(changed, vendored.Dir+"/"+chart+".yaml") {
			if err := b.fetch(chart); err != nil {
				b.fail(vendored.Dir+"/"+chart+".yaml", err)
			}
		}
	}
	if changed, err = changedFiles(); err != nil {
		return err
	}
	made, err := models.OnDisk(".")
	if err != nil {
		return err
	}
	// A list alone may have changed in what names no version, such as a comment.
	for _, file := range changed {
		chart, _, in := strings.Cut(strings.TrimPrefix(file, "charts/"), "/")
		if !in || !strings.HasPrefix(file, "charts/") || slices.Contains(made, chart) {
			continue
		}
		if err := b.raise(chart); err != nil {
			b.fail("charts/"+chart, err)
		}
	}
	b.copies(made)
	if _, ok := b.raised[models.Engine]; ok {
		if err := b.models(); err != nil {
			b.fail(models.Dir, err)
		}
	}
	if err := b.templates(changed); err != nil {
		return err
	}
	for _, c := range sorted(b.raised) {
		fmt.Printf("%s: %s, was %s\n", c, b.raised[c].To, b.raised[c].From)
	}
	for _, tool := range []string{"./hack/apps", "./hack/images"} {
		if err := run("go", "run", tool); err != nil {
			b.fail(tool, err)
		}
	}
	return nil
}

// fetch completes the list of a chart whose subcharts moved, and vendors them.
func (b *bumper) fetch(chart string) error {
	file := vendored.Dir + "/" + chart + ".yaml"
	text, err := read(file)
	if err != nil {
		return err
	}
	before, err := committed(file)
	if err != nil {
		return err
	}
	var was []vendored.Subchart
	if err := yaml.Unmarshal([]byte(before), &was); err != nil {
		return err
	}
	moved := map[string]bump.Change{}
	for _, s := range b.lists[chart] {
		for _, old := range was {
			if s.Local != "" || old.Name != s.Name || old.Version == s.Version {
				continue
			}
			c := bump.Change{From: old.Version, To: s.Version}
			moved[s.Name] = c
			if s.SHA256 != old.SHA256 {
				continue
			}
			url := s.URL
			if url == old.URL {
				if url, err = bump.URL(s.URL, c); err != nil {
					return err
				}
			}
			out, err := exec.Command("go", "run", "./hack/vendor", "-digest", url, s.Version).Output()
			if err != nil {
				return fmt.Errorf("the package %s: %w", url, withOutput(err))
			}
			if text, err = bump.Listed(text, s.URL, url, s.SHA256, strings.TrimSpace(string(out))); err != nil {
				return err
			}
		}
	}
	if len(moved) == 0 {
		return nil
	}
	if err := write(file, text); err != nil {
		return err
	}
	type state struct {
		version, app string
		tags         map[string]string
	}
	look := func(name string) (state, error) {
		dir := filepath.Join("charts", chart, "charts", name)
		meta, err := metadata(dir)
		if err != nil {
			return state{}, err
		}
		texts, err := textsOf(dir)
		return state{meta.Version, meta.AppVersion, bump.Tags(texts, meta.AppVersion)}, err
	}
	old := map[string]state{}
	for name := range moved {
		if old[name], err = look(name); err != nil {
			return err
		}
	}
	if err := run("go", "run", "./hack/vendor", chart); err != nil {
		return err
	}
	values, err := read("charts/" + chart + "/values.yaml")
	if err != nil {
		return err
	}
	meta, err := read("charts/" + chart + "/Chart.yaml")
	if err != nil {
		return err
	}
	for _, name := range sorted(moved) {
		now, err := look(name)
		if err != nil {
			return err
		}
		// An index may write a v that the chart itself does not have: the list has the chart's.
		if c := moved[name]; now.version != c.To && strings.TrimPrefix(now.version, "v") == strings.TrimPrefix(c.To, "v") {
			if text, err = bump.Dependency(text, name, now.version); err != nil {
				return err
			}
			if err := write(file, text); err != nil {
				return err
			}
			moved[name] = bump.Change{From: c.From, To: now.version}
		}
		values = bump.WithSubchart(values, old[name].tags, now.tags)
		if meta, err = bump.Dependency(meta, name, moved[name].To); err != nil {
			return err
		}
		if old[name].app != now.app {
			b.said[chart] = append(b.said[chart], bump.Change{From: old[name].app, To: now.app})
		}
		b.said[chart] = append(b.said[chart], moved[name])
	}
	if err := write("charts/"+chart+"/values.yaml", values); err != nil {
		return err
	}
	return write("charts/"+chart+"/Chart.yaml", meta)
}

// raise gives the chart its appVersion and its next version.
func (b *bumper) raise(chart string) error {
	if _, ok := b.raised[chart]; ok {
		return nil
	}
	file := "charts/" + chart + "/Chart.yaml"
	was, err := committed(file)
	if err != nil {
		return err
	}
	var before, now struct{ Version, AppVersion string }
	if err := yaml.Unmarshal([]byte(was), &before); err != nil {
		return err
	}
	text, err := read(file)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal([]byte(text), &now); err != nil {
		return err
	}
	values := "charts/" + chart + "/values.yaml"
	var changes []bump.Change
	if old, err := committed(values); err == nil {
		new, err := read(values)
		if err != nil {
			return err
		}
		changes = bump.Changes(old, new)
		if more := bump.Versions(new, changes); more != new {
			if err := write(values, more); err != nil {
				return err
			}
		}
	}
	// The catalog's own image goes before what the chart of others says.
	changes = append(changes, b.said[chart]...)
	minor := false
	for _, c := range changes {
		app, ok := bump.AppVersion(before.AppVersion, c)
		if !ok || now.AppVersion != before.AppVersion {
			continue
		}
		if text, err = bump.Set(text, "appVersion", app); err != nil {
			return err
		}
		now.AppVersion = app
		minor = bump.Change{From: before.AppVersion, To: app}.Major()
	}
	if now.Version == before.Version {
		if now.Version, err = bump.Raise(before.Version, minor); err != nil {
			return err
		}
		if text, err = bump.Set(text, "version", now.Version); err != nil {
			return err
		}
	}
	b.raised[chart] = bump.Change{From: before.Version, To: now.Version}
	return write(file, text)
}

// copies vendors the charts again that have a copy of one with a new version, and raises theirs, until no more
// follow. The model apps' copies are make models'.
func (b *bumper) copies(made []string) {
	done := map[string]bool{}
	for again := true; again; {
		again = false
		for _, chart := range sorted(b.lists) {
			if slices.Contains(made, chart) || done[chart] {
				continue
			}
			var of []string
			for _, s := range b.lists[chart] {
				if _, ok := b.raised[s.Local]; ok && s.Local != "" {
					of = append(of, s.Local)
				}
			}
			if len(of) == 0 {
				continue
			}
			// A chart that is copied itself, and copies another, waits for that one.
			done[chart], again = true, true
			if err := b.copy(chart, of); err != nil {
				b.fail("charts/"+chart, err)
			}
		}
	}
}

func (b *bumper) copy(chart string, of []string) error {
	if err := run("go", "run", "./hack/vendor", chart); err != nil {
		return err
	}
	file := "charts/" + chart + "/Chart.yaml"
	text, err := read(file)
	if err != nil {
		return err
	}
	for _, name := range of {
		if text, err = bump.Dependency(text, name, b.raised[name].To); err != nil {
			return err
		}
	}
	if err := write(file, text); err != nil {
		return err
	}
	return b.raise(chart)
}

// models raises the version of every model file, as each app has a copy of charts/vllm, and makes the apps.
func (b *bumper) models() error {
	all, err := models.Load(".")
	if err != nil {
		return err
	}
	for _, m := range all {
		file := models.Dir + "/" + m.Name + ".yaml"
		there, err := lines("git", "ls-tree", "--name-only", "HEAD", "--", file)
		if err != nil {
			return err
		}
		if len(there) == 0 {
			// A model that this change adds has its first version.
			continue
		}
		was, err := committed(file)
		if err != nil {
			return err
		}
		var before struct{ ChartVersion string }
		if err := yaml.Unmarshal([]byte(was), &before); err != nil {
			return err
		}
		if before.ChartVersion != m.ChartVersion {
			continue
		}
		next, err := bump.Raise(m.ChartVersion, false)
		if err != nil {
			return err
		}
		text, err := read(file)
		if err != nil {
			return err
		}
		if text, err = bump.Set(text, "chartVersion", next); err != nil {
			return err
		}
		if err := write(file, text); err != nil {
			return err
		}
	}
	if err := run("go", "run", "./hack/models"); err != nil {
		return fmt.Errorf("%w (a new vLLM needs make check-engine and make check-apis first, where Docker is)", err)
	}
	return nil
}

// templates gives the next version to each stack template that changed or installs a chart with a new one.
func (b *bumper) templates(changed []string) error {
	files, err := filepath.Glob("catalog/templates/*.yaml")
	if err != nil {
		return err
	}
	type renamed struct {
		from, to string
		apps     []string
	}
	var names []renamed
	for _, file := range files {
		text, err := read(file)
		if err != nil {
			return err
		}
		var apps []string
		for _, chart := range sorted(b.raised) {
			next, ok := bump.Task(text, chart, b.raised[chart])
			if ok {
				text, apps = next, append(apps, chart)
			}
		}
		// A file that is new already had its name changed by an earlier run.
		if _, err := committed(file); err != nil || (len(apps) == 0 && !slices.Contains(changed, file)) {
			if len(apps) > 0 {
				if err := write(file, text); err != nil {
					return err
				}
			}
			continue
		}
		var t struct {
			Metadata struct{ Name string }
			Spec     struct{ Name, Version string }
		}
		if err := yaml.Unmarshal([]byte(text), &t); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		next, err := bump.Raise(t.Spec.Version, false)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		r := renamed{t.Metadata.Name, t.Spec.Name + "-" + next, apps}
		version := regexp.MustCompile(`(?m)^(  version: "?)` + regexp.QuoteMeta(t.Spec.Version) + `("?)$`)
		if len(version.FindAllString(text, -1)) != 1 || r.from != t.Spec.Name+"-"+t.Spec.Version {
			b.fail(file, errors.New("its name or its one line spec.version is not as the others have it"))
			continue
		}
		text = bump.Name(version.ReplaceAllString(text, "${1}"+next+"${2}"), r.from, r.to)
		if err := write(path.Join(path.Dir(file), r.to+".yaml"), text); err != nil {
			return err
		}
		if err := os.Remove(file); err != nil {
			return err
		}
		names = append(names, r)
		fmt.Printf("%s: was %s\n", r.to, r.from)
	}
	if len(names) == 0 {
		return nil
	}
	places, err := lines("git", "ls-files", "README.md", "docs", "test", "catalog/templates")
	if err != nil {
		return err
	}
	for _, file := range places {
		text, err := read(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		next := text
		for _, r := range names {
			next = bump.Name(next, r.from, r.to)
			for _, app := range r.apps {
				next = bump.Row(next, r.to, app, b.raised[app])
			}
		}
		if next != text {
			if err := write(file, next); err != nil {
				return err
			}
		}
	}
	return nil
}

const litellmFile = "images/litellm/Dockerfile"

var official = regexp.MustCompile(`(?m)^ARG OFFICIAL=\S+:(v[0-9.]+)@sha256:`)

// litellm names the image that images/litellm makes of the official one, the first of its version.
func litellm() error {
	was, err := committed(litellmFile)
	if err != nil {
		return err
	}
	text, err := read(litellmFile)
	if err != nil {
		return err
	}
	from, to := official.FindStringSubmatch(was), official.FindStringSubmatch(text)
	if from == nil || to == nil {
		return errors.New("it has no line ARG OFFICIAL with a version and a digest")
	}
	if from[1] == to[1] {
		return nil
	}
	if err := write(litellmFile, strings.Replace(text, "LITELLM_RELEASE_TAG="+from[1]+" ", "LITELLM_RELEASE_TAG="+to[1]+" ", 1)); err != nil {
		return err
	}
	const values = "charts/litellm/values.yaml"
	if text, err = read(values); err != nil {
		return err
	}
	tag := regexp.MustCompile(`(?m)^(  tag: )` + regexp.QuoteMeta(from[1]) + `-oss\.\d+$`)
	if len(tag.FindAllString(text, -1)) != 1 {
		return fmt.Errorf("%s does not name one image of %s", values, from[1])
	}
	return write(values, tag.ReplaceAllString(text, "${1}"+to[1]+"-oss.1"))
}

func metadata(dir string) (m struct{ Version, AppVersion string }, err error) {
	text, err := read(filepath.Join(dir, "Chart.yaml"))
	if err != nil {
		return m, err
	}
	return m, yaml.Unmarshal([]byte(text), &m)
}

// textsOf reads the chart's values and templates.
func textsOf(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains([]string{".yaml", ".yml", ".tpl"}, filepath.Ext(file)) {
			return err
		}
		text, err := read(file)
		out = append(out, text)
		return err
	})
	return out, err
}

// changedFiles are those that differ from the last commit, new and deleted ones too.
func changedFiles() ([]string, error) {
	tracked, err := lines("git", "diff", "--name-only", "--no-renames", "HEAD")
	if err != nil {
		return nil, err
	}
	added, err := lines("git", "ls-files", "--others", "--exclude-standard")
	return append(tracked, added...), err
}

// committed is the file as the last commit has it.
func committed(file string) (string, error) {
	out, err := exec.Command("git", "show", "HEAD:"+filepath.ToSlash(file)).Output()
	return string(out), withOutput(err)
}

func lines(name string, args ...string) ([]string, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return nil, withOutput(err)
	}
	return strings.Fields(string(out)), nil
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	out := &strings.Builder{}
	cmd.Stderr = out
	err := cmd.Run()
	fmt.Fprint(os.Stderr, out)
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return nil
}

func withOutput(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return err
}

func read(file string) (string, error) {
	data, err := os.ReadFile(filepath.FromSlash(file))
	return string(data), err
}

func write(file, text string) error {
	return os.WriteFile(filepath.FromSlash(file), []byte(text), 0o644)
}

func sorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
