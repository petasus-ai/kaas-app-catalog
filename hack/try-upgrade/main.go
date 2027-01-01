// try-upgrade tries a new version of an app on a real cluster, as a cluster that has the app gets it: it installs
// the version of another commit, puts something into it, upgrades it to the version of this tree, and looks whether the
// app works and still has what was put there. The workflow try.yml runs it for the pull requests of Renovate. Run it
// at the repository's top, with KUBECONFIG set to the cluster's file:
//
//	try-upgrade [-base origin/main] [-list] [-keep] [app]...
//
// Without an app it takes those whose charts have another version than in -base. -list only says which. -keep leaves the
// app of a try that failed, to look at it.
//
// How an app is tried stands in test/upgrade/<app>: README.md there. An app without that is named, and not tried.
//
// It deletes the project try-<app> and the app's CustomResourceDefinitions, so it works only on a cluster that says it is
// there for this: kubectl annotate namespace kube-system catalog.petasus.io/try-upgrade=true
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/yaml"
)

const (
	casesDir   = "test/upgrade"
	annotation = "catalog.petasus.io/try-upgrade"
)

// Case is test/upgrade/<app>/case.yaml.
type Case struct {
	App string `json:"-"`
	// Covers are the charts whose new version is tried with this one, such as the app's CustomResourceDefinitions.
	Covers []string `json:"covers,omitempty"`
	// First are the apps it needs, installed before it and upgraded before it.
	First []string `json:"first,omitempty"`
	// Groups are the API groups of the CustomResourceDefinitions that it leaves in the cluster.
	Groups []string `json:"groups,omitempty"`
	// License says why the app's license need not be compared, where its source has no tag of the appVersion.
	License string `json:"license,omitempty"`
}

func main() {
	base := flag.String("base", "origin/main", "the commit whose versions are installed first")
	list := flag.Bool("list", false, "only say what would be tried")
	keep := flag.Bool("keep", false, "leave the app of a try that failed")
	flag.Parse()
	if err := run(*base, *list, *keep, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(base string, list, keep bool, apps []string) error {
	cases, err := Cases(".")
	if err != nil {
		return err
	}
	// What main got since the branch began is not of this branch.
	out, err := output("git", "merge-base", base, "HEAD")
	if err != nil {
		return err
	}
	base = strings.TrimSpace(out)
	if len(apps) == 0 {
		if apps, err = changed(base); err != nil {
			return err
		}
	}
	tries, without := Choose(cases, apps)
	for _, app := range without {
		fmt.Printf("::warning::%s has a new version, and no try in %s: nothing says whether it can be upgraded\n", app, casesDir)
		summary("- ➖ `%s`: not tried, `%s` has nothing for it", app, casesDir)
	}
	if list {
		for _, c := range tries {
			fmt.Println(c.App)
		}
		return nil
	}
	if len(tries) == 0 {
		return verdict(append(person(nil, without, nil, ""), "nothing was tried"))
	}
	if os.Getenv("KUBECONFIG") == "" && os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		return errors.New("set KUBECONFIG to the file of a cluster that is there for tests")
	}
	mark, err := output("kubectl", "get", "namespace", "kube-system", "-o", `jsonpath={.metadata.annotations.catalog\.petasus\.io/try-upgrade}`)
	if err != nil {
		return err
	}
	if mark != "true" {
		return fmt.Errorf("this cluster is not for tests: its namespace kube-system lacks the annotation %s=true", annotation)
	}
	old, err := os.MkdirTemp("", "try-upgrade")
	if err != nil {
		return err
	}
	defer os.RemoveAll(old)
	if err := command("git", "worktree", "add", "--force", "--detach", old, base); err != nil {
		return err
	}
	defer func() { _ = command("git", "worktree", "remove", "--force", old) }()

	var failed []string
	for _, c := range tries {
		start := time.Now()
		from, to := chartOf(old, c.App).Version, chartOf(".", c.App).Version
		fmt.Printf("\n=== %s %s -> %s\n", c.App, from, to)
		err := try(c, old)
		took := time.Since(start).Round(time.Second)
		if err != nil {
			failed = append(failed, c.App)
			fmt.Printf("::error::%s %s -> %s: %v\n", c.App, from, to, err)
			summary("- ❌ `%s` %s → %s: %v (%s)", c.App, from, to, err, took)
			diagnose(c)
			if keep {
				return fmt.Errorf("%s failed, and is left in the project %s", c.App, c.project())
			}
		} else {
			fmt.Printf("=== %s: the upgrade works (%s)\n", c.App, took)
			summary("- ✅ `%s` %s → %s: upgraded, works, and has its data (%s)", c.App, from, to, took)
		}
		if err := clean(c); err != nil {
			return fmt.Errorf("%s: it cannot be deleted: %w", c.App, err)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("failed: %s", strings.Join(failed, ", "))
	}
	return verdict(person(tries, without, apps, old))
}

func (c Case) project() string { return "try-" + c.App }

// Cases reads test/upgrade of the repository at root.
func Cases(root string) ([]Case, error) {
	files, err := filepath.Glob(filepath.Join(root, casesDir, "*", "case.yaml"))
	if err != nil {
		return nil, err
	}
	var all []Case
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		c := Case{App: filepath.Base(filepath.Dir(file))}
		if err := yaml.UnmarshalStrict(text, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		all = append(all, c)
	}
	return all, nil
}

// Choose gives the tries for the charts, each once, and the charts that no try is for.
func Choose(cases []Case, charts []string) (tries []Case, without []string) {
	for _, chart := range charts {
		i := slices.IndexFunc(cases, func(c Case) bool { return c.App == chart || slices.Contains(c.Covers, chart) })
		if i < 0 {
			without = append(without, chart)
			continue
		}
		if !slices.ContainsFunc(tries, func(c Case) bool { return c.App == cases[i].App }) {
			tries = append(tries, cases[i])
		}
	}
	return tries, without
}

// changed gives the charts of another version than in base. A chart that base lacks has nothing to upgrade.
func changed(base string) ([]string, error) {
	files, err := filepath.Glob("charts/*/Chart.yaml")
	if err != nil {
		return nil, err
	}
	out, err := output("git", "diff", "--name-only", "--diff-filter=M", base, "--", "charts/*/Chart.yaml")
	if err != nil {
		return nil, err
	}
	touched := strings.Fields(out)
	var apps []string
	for _, file := range files {
		if !slices.Contains(touched, filepath.ToSlash(file)) {
			continue
		}
		before, err := output("git", "show", base+":"+filepath.ToSlash(file))
		if err != nil {
			return nil, err
		}
		now, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if parse([]byte(before)).Version != parse(now).Version {
			apps = append(apps, filepath.Base(filepath.Dir(file)))
		}
	}
	return apps, nil
}

type chart struct {
	Version    string `json:"version"`
	AppVersion string `json:"appVersion"`
}

func parse(text []byte) chart {
	var c chart
	_ = yaml.Unmarshal(text, &c)
	return c
}

func chartOf(root, app string) chart {
	text, _ := os.ReadFile(filepath.Join(root, "charts", app, "Chart.yaml"))
	return parse(text)
}

func try(c Case, old string) error {
	if err := clean(c); err != nil {
		return fmt.Errorf("what an earlier try left cannot be deleted: %w", err)
	}
	if err := command("kubectl", "create", "namespace", c.project()); err != nil {
		return err
	}
	// The cluster lets the pods of a project with this label reach nothing of the network around it (deploy/try-runner).
	if err := command("kubectl", "label", "namespace", c.project(), annotation+"=true"); err != nil {
		return err
	}
	if err := prober(c); err != nil {
		return fmt.Errorf("the pod that asks the app: %w", err)
	}
	// Until the upgrade, a failure says nothing of the new version.
	if err := script(c, "prepare.sh", "old", old); err != nil {
		return fmt.Errorf("before the upgrade, prepare.sh: %w", err)
	}
	if err := install(c, old); err != nil {
		return fmt.Errorf("before the upgrade, the version of main: %w", err)
	}
	for _, name := range []string{"seed.sh", "check.sh"} {
		if err := script(c, name, "old", old); err != nil {
			return fmt.Errorf("before the upgrade, %s: %w", name, err)
		}
	}
	if err := install(c, "."); err != nil {
		return fmt.Errorf("the upgrade: %w", err)
	}
	if err := script(c, "check.sh", "new", "."); err != nil {
		return fmt.Errorf("after the upgrade, check.sh: %w", err)
	}
	return nil
}

// install installs or upgrades the apps with the charts of the tree at root, and waits until they are ready.
func install(c Case, root string) error {
	for _, app := range append(slices.Clone(c.First), c.App) {
		args := []string{"upgrade", "--install", app, filepath.Join(root, "charts", app), "-n", c.project(), "--wait", "--wait-for-jobs", "--timeout", "15m"}
		values := filepath.Join(casesDir, c.App, app+".values.yaml")
		if _, err := os.Stat(values); err == nil {
			args = append(args, "-f", values)
		}
		if err := command("helm", args...); err != nil {
			return fmt.Errorf("%s %s: %w", app, chartOf(root, app).Version, err)
		}
	}
	return nil
}

// prober starts the pod probe in the app's project, from where the scripts ask the app.
func prober(c Case) error {
	image, err := probeImage(".")
	if err != nil {
		return err
	}
	if err := command("kubectl", "run", "probe", "-n", c.project(), "--image", image, "--restart=Never", "--command", "--", "sleep", "86400"); err != nil {
		return err
	}
	return command("kubectl", "wait", "-n", c.project(), "--for=condition=Ready", "pod/probe", "--timeout=5m")
}

// probeImage is the curl of the catalog, as Grafana's chart names it.
func probeImage(root string) (string, error) {
	text, err := os.ReadFile(filepath.Join(root, "charts", "grafana", "values.yaml"))
	if err != nil {
		return "", err
	}
	var values struct {
		Grafana struct {
			Image struct{ Registry, Repository, Tag string } `json:"downloadDashboardsImage"`
		} `json:"grafana"`
	}
	if err := yaml.Unmarshal(text, &values); err != nil {
		return "", err
	}
	i := values.Grafana.Image
	if i.Registry == "" || i.Repository == "" || i.Tag == "" {
		return "", errors.New("charts/grafana names no curl image")
	}
	return i.Registry + "/" + i.Repository + ":" + i.Tag, nil
}

// script runs a script of the case after lib.sh. One that the case does not have is nothing to do.
func script(c Case, name, phase, root string) error {
	file := filepath.Join(casesDir, c.App, name)
	text, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	lib, err := os.ReadFile(filepath.Join(casesDir, "lib.sh"))
	if err != nil {
		return err
	}
	fmt.Printf("--- %s (%s)\n", file, phase)
	return bash(string(lib)+"\n"+string(text), "NAMESPACE="+c.project(), "RELEASE="+c.App, "PHASE="+phase,
		"APP_VERSION="+chartOf(root, c.App).AppVersion)
}

// bash runs a text with nothing on its input. Were the text the input, the first kubectl exec -i in it would read the
// rest, and the script would end there as if all of it had passed.
func bash(text string, env ...string) error {
	cmd := exec.Command("bash", "-c", text)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), env...)
	return cmd.Run()
}

// clean deletes what a try made. The apps leave their volumes and CustomResourceDefinitions when they are deleted.
func clean(c Case) error {
	ns, err := output("kubectl", "get", "namespace", c.project(), "--ignore-not-found", "-o", "name")
	if err != nil {
		return err
	}
	// The objects first, while their operator is there to take its finalizers off them.
	crds, err := definitions(c)
	if err != nil {
		return err
	}
	for _, crd := range crds {
		if err := command("kubectl", "delete", crd, "--all", "--all-namespaces", "--timeout=3m"); err != nil {
			return err
		}
	}
	if ns != "" {
		apps := append(slices.Clone(c.First), c.App)
		slices.Reverse(apps)
		for _, app := range apps {
			if err := command("helm", "uninstall", app, "-n", c.project(), "--ignore-not-found", "--wait", "--timeout", "5m"); err != nil {
				return err
			}
		}
		if err := command("kubectl", "delete", "namespace", c.project(), "--timeout=5m"); err != nil {
			return err
		}
	}
	for _, crd := range crds {
		if err := command("kubectl", "delete", "customresourcedefinition", crd, "--timeout=3m"); err != nil {
			return err
		}
	}
	return nil
}

// definitions names the CustomResourceDefinitions of the case's groups that the cluster has.
func definitions(c Case) ([]string, error) {
	if len(c.Groups) == 0 {
		return nil, nil
	}
	out, err := output("kubectl", "get", "customresourcedefinitions", "-o", `jsonpath={range .items[*]}{.metadata.name}{"\n"}{end}`)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, name := range strings.Fields(out) {
		if _, group, _ := strings.Cut(name, "."); slices.Contains(c.Groups, group) {
			names = append(names, name)
		}
	}
	return names, nil
}

// diagnose prints what shows why a try failed.
func diagnose(c Case) {
	fmt.Println("::group::The pods, events and logs of " + c.project())
	_ = command("kubectl", "get", "pods,persistentvolumeclaims", "-n", c.project(), "-o", "wide")
	_ = command("kubectl", "get", "events", "-n", c.project(), "--sort-by=.lastTimestamp")
	pods, _ := output("kubectl", "get", "pods", "-n", c.project(), "-o", "name")
	for _, pod := range strings.Fields(pods) {
		if pod == "pod/probe" {
			continue
		}
		fmt.Println("--- " + pod)
		_ = command("kubectl", "logs", "-n", c.project(), pod, "--all-containers", "--prefix", "--tail=80")
		_ = command("kubectl", "logs", "-n", c.project(), pod, "--all-containers", "--prefix", "--tail=40", "--previous")
	}
	fmt.Println("::endgroup::")
}

func command(name string, args ...string) error {
	fmt.Println("$", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func output(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// summary adds a line to the page of the workflow's run on GitHub.
func summary(format string, args ...any) {
	file := os.Getenv("GITHUB_STEP_SUMMARY")
	if file == "" {
		return
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}
