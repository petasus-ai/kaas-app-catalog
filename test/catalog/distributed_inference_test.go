package catalog

import (
	"reflect"
	"testing"

	"github.com/petasus-ai/kaas-app-catalog/internal/templates"
)

// The template distributed-inference-base installs the three operators of distributed-inference, the
// same versions with the same values in the same order, and nothing else. A cluster takes one of the two:
// the platform refuses the second stack as each of these apps is one per cluster.
func TestTheInferenceBaseIsTheOperatorsOfDistributedInference(t *testing.T) {
	t.Parallel()
	c := load(t)
	tasks := map[string][]templates.Task{}
	for _, tpl := range c.Templates {
		if name := tpl.SpecName(); name == "distributed-inference" || name == "distributed-inference-base" {
			list, err := templates.Tasks(tpl.Object)
			if err != nil {
				t.Fatal(err)
			}
			tasks[name] = list
		}
	}
	base := tasks["distributed-inference-base"]
	if len(base) != 3 {
		t.Fatalf("the base has %d tasks, not the three operators", len(base))
	}
	whole := map[string]templates.Task{}
	for _, task := range tasks["distributed-inference"] {
		whole[task.Name] = task
	}
	for _, task := range base {
		if task.Helm == nil || task.Helm.Project != "distributed-inference-base" {
			t.Errorf("the task %s is no app in the project distributed-inference-base", task.Name)
			continue
		}
		same := *task.Helm
		same.Project = "distributed-inference"
		task.Helm = &same
		if !reflect.DeepEqual(task, whole[task.Name]) {
			t.Errorf("the task %s is not that of distributed-inference:\n%+v\n%+v", task.Name, task, whole[task.Name])
		}
		ch, err := c.ChartFor(same.App, same.Version)
		if err != nil {
			t.Error(err)
			continue
		}
		if ch.Metadata.Annotations["catalog.petasus.io/single-instance"] != "true" {
			t.Errorf("the app %s is not one per cluster: a second stack would install it again", same.App)
		}
	}
}
