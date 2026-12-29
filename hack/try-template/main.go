// try-template installs a stack template's tasks with helm and kubectl, in order, as the platform's
// stack controller would, reading each output from the cluster. It is for a test cluster: run it
// at the repository's top, with KUBECONFIG set to that cluster's file. Of a manifest task it waits for
// the Jobs, and not for custom resources.
//
//	try-template <template file> [-n] [-domain d] [-from task] [-values task=file.yaml]... [param=value]...
//
// -n only prints what it would install; -from starts at a task, the ones before it installed
// already; -values adds a file to a task's values.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/templates"
)

func die(err error, what string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, what+":", err)
		os.Exit(1)
	}
}

func main() {
	kc := os.Getenv("KUBECONFIG")
	if len(os.Args) < 2 || kc == "" {
		die(fmt.Errorf("give a template file, and KUBECONFIG"), "usage")
	}
	repo, file := ".", os.Args[1]
	dry, from, domain := false, "", "c1.example.org"
	extra := map[string]string{}
	samples := map[string]interface{}{}
	for i := 2; i < len(os.Args); i++ {
		switch a := os.Args[i]; a {
		case "-n":
			dry = true
		case "-domain":
			i++
			domain = os.Args[i]
		case "-from":
			i++
			from = os.Args[i]
		case "-values":
			i++
			k, v, _ := strings.Cut(os.Args[i], "=")
			extra[k] = v
		default:
			k, v, _ := strings.Cut(a, "=")
			var val interface{}
			die(yaml.Unmarshal([]byte(v), &val), k)
			samples[k] = val
		}
	}
	t, err := templates.LoadFile(file)
	die(err, "load")
	obj, err := templates.Fill(t.Object, templates.Values{RouteDomain: domain, RouteScheme: "http"})
	die(err, "fill")
	params, err := templates.Parameters(obj, samples)
	die(err, "parameters")
	tasks, err := templates.Tasks(obj)
	die(err, "tasks")
	tmp, err := os.MkdirTemp("", "try-template")
	die(err, "tmp")
	defer os.RemoveAll(tmp)
	run := func(name string, args ...string) (string, error) {
		c := exec.Command(name, args...)
		c.Env = append(os.Environ(), "KUBECONFIG="+kc)
		c.Stderr = os.Stderr
		out, err := c.Output()
		return string(out), err
	}
	outputs := map[string]map[string]interface{}{}
	skipping := from != ""
	for _, task := range tasks {
		if task.Name == from {
			skipping = false
		}
		visible := map[string]map[string]interface{}{}
		for n := range templates.Upstream(tasks, task) {
			visible[n] = outputs[n]
		}
		data := templates.Data{Values: params, Outputs: visible}
		f := filepath.Join(tmp, task.Name+".yaml")
		switch {
		case task.Helm != nil:
			vals, err := templates.RenderValues(task.Helm.Values, data)
			die(err, task.Name)
			b, _ := yaml.Marshal(vals)
			fmt.Printf("--- task %s: %s %s as %s in %s\n%s", task.Name, task.Helm.App, task.Helm.Version, task.Helm.ReleaseName, task.Helm.Project, b)
			die(os.WriteFile(f, b, 0o600), "write")
			if !dry && !skipping {
				args := []string{"upgrade", "--install", task.Helm.ReleaseName, filepath.Join(repo, "charts", task.Helm.App), "-n", task.Helm.Project, "--create-namespace", "-f", f, "--wait", "--wait-for-jobs", "--timeout", "30m"}
				if e := extra[task.Name]; e != "" {
					args = append(args, "-f", e)
				}
				out, err := run("helm", args...)
				fmt.Print(out)
				die(err, "task "+task.Name)
			}
		case task.Manifest != nil:
			text, err := templates.RenderManifest(task.Manifest.Manifest, data)
			die(err, task.Name)
			fmt.Printf("--- task %s: manifest in %s\n%s\n", task.Name, task.Manifest.Project, text)
			die(os.WriteFile(f, []byte(text), 0o600), "write")
			if !dry && !skipping {
				// The platform makes the project when it is not there, and so does helm above.
				if ns, err := run("kubectl", "get", "namespace", task.Manifest.Project, "--ignore-not-found", "-o", "name"); err != nil || ns == "" {
					_, err = run("kubectl", "create", "namespace", task.Manifest.Project)
					die(err, "project "+task.Manifest.Project)
				}
				out, err := run("kubectl", "apply", "-n", task.Manifest.Project, "-f", f)
				fmt.Print(out)
				die(err, "task "+task.Name)
				for _, doc := range strings.Split("\n"+text, "\n---") {
					var job struct {
						Kind     string `json:"kind"`
						Metadata struct {
							Name      string `json:"name"`
							Namespace string `json:"namespace"`
						} `json:"metadata"`
					}
					if yaml.Unmarshal([]byte(doc), &job) != nil || job.Kind != "Job" {
						continue
					}
					if job.Metadata.Namespace == "" {
						job.Metadata.Namespace = task.Manifest.Project
					}
					out, err := run("kubectl", "wait", "--for=condition=complete", "--timeout=15m", "-n", job.Metadata.Namespace, "job/"+job.Metadata.Name)
					fmt.Print(out)
					die(err, "task "+task.Name)
				}
			}
		}
		outputs[task.Name] = map[string]interface{}{}
		for _, o := range task.Outputs {
			val := "<" + task.Name + "." + o.Name + ">"
			if !dry {
				val, err = run("kubectl", "get", o.Kind, o.ObjectName, "-n", o.Namespace, "-o", "jsonpath={"+strings.Trim(o.JSONPath, "{}")+"}")
				die(err, "output "+o.Name)
				if val == "" {
					die(fmt.Errorf("empty"), "output "+task.Name+"."+o.Name)
				}
			}
			fmt.Printf("    output %s.%s = %s\n", task.Name, o.Name, val)
			outputs[task.Name][o.Name] = val
		}
	}
}
