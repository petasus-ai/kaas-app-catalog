package catalog

import (
	"fmt"
	"testing"
	"time"
)

// readyTimeout is the annotation from which the platform takes how long a chart may start, 12 hours at most
// (ks-controller-manager, helmrelease/readiness.go).
const readyTimeout = "catalog.petasus.io/ready-timeout"

func TestReadyTimeouts(t *testing.T) {
	t.Parallel()
	for name, ch := range load(t).Charts {
		text, ok := ch.Metadata.Annotations[readyTimeout]
		if !ok {
			continue
		}
		if d, err := time.ParseDuration(text); err != nil || d <= 15*time.Minute || d > 12*time.Hour {
			t.Errorf("%s: %s is %q, which is no time from 15 minutes to 12 hours", name, readyTimeout, text)
		}
	}
}

// Kubernetes calls the Deployment failed after its own deadline, whatever the platform waits.
func TestVLLMMayStartForLong(t *testing.T) {
	t.Parallel()
	limit, err := time.ParseDuration(vllm(t).Metadata.Annotations[readyTimeout])
	if err != nil {
		t.Fatal(err)
	}
	objs, err := renderVLLM(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(at(t, one(t, objs, "Deployment"), "spec", "progressDeadlineSeconds")); got != fmt.Sprint(int(limit.Seconds())) {
		t.Errorf("the Deployment may take %s seconds, and the app %v", got, limit)
	}
}

// The apps of one model have vllm in them, and with it its time.
func TestModelAppsMayStartForLong(t *testing.T) {
	t.Parallel()
	want, found := vllm(t).Metadata.Annotations[readyTimeout], 0
	for name, ch := range load(t).Charts {
		for _, in := range ch.Dependencies() {
			if in.Name() != "vllm" {
				continue
			}
			found++
			if got := in.Metadata.Annotations[readyTimeout]; got != want {
				t.Errorf("the vllm in %s has %q, want %q: run make models", name, got, want)
			}
		}
	}
	if found == 0 {
		t.Error("no app has vllm in it")
	}
}
