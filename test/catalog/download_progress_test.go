package catalog

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Both charts have the same script beside their download, and only where it is asked for: turning it on starts a
// model that runs anew.
func TestDownloadProgress(t *testing.T) {
	t.Parallel()
	var scripts [2][]byte
	for i, chart := range []string{"vllm", "dynamo-model"} {
		data, err := os.ReadFile(filepath.Join(root, "charts", chart, "files", "download-progress.py"))
		if err != nil {
			t.Fatal(err)
		}
		scripts[i] = data
	}
	if !bytes.Equal(scripts[0], scripts[1]) {
		t.Error("charts/dynamo-model/files/download-progress.py is not the one of charts/vllm any more")
	}
	download := func(chart, text string) string {
		if chart == "vllm" {
			objs := rendered(t, text)
			return at(t, one(t, objs, "Deployment"), "spec", "template", "spec", "initContainers", 0, "args", 0).(string)
		}
		return at(t, component(t, mustDynamo(t, text), "decode"), "podTemplate", "spec", "initContainers", 0, "args", 0).(string)
	}
	for _, c := range []struct{ chart, more string }{
		{"vllm", ""}, {"vllm", ", id: zai/Own, trustRemoteCode: true, revision: " + commit}, {"dynamo-model", ""},
	} {
		if off := download(c.chart, "model: {progress: false"+c.more+"}"); strings.Contains(off, "PROGRESS") {
			t.Errorf("%s says how far it is without being asked", c.chart)
		}
		on := download(c.chart, "model: {progress: true"+c.more+"}")
		// The words of the script end where the shell looks for their end, and the download comes after.
		if !strings.Contains(on, "<<'PROGRESS' &\n\"\"\"Says") || !strings.Contains(on, "\nPROGRESS\n") ||
			strings.Index(on, "\nPROGRESS\n") > strings.Index(on, "hf download \"$MODEL_ID\"") {
			t.Errorf("%s: the download is\n%s", c.chart, on)
		}
		if out, err := exec.Command("sh", "-nc", on).CombinedOutput(); err != nil {
			t.Errorf("%s: %v: %s", c.chart, err, out)
		}
	}
}

// The script tells the files of this commit from what else is on the volume.
func TestDownloadProgressCounts(t *testing.T) {
	t.Parallel()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3")
	}
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Hugging Face's library, as much of it as is asked.
	write("lib/huggingface_hub/__init__.py", `
class Of:
    def __init__(self, **values): self.__dict__.update(values)
class HfApi:
    def model_info(self, model, revision, files_metadata):
        assert (model, revision, files_metadata) == ("o/M", "c1", True)
        big = lambda name, sha, size: Of(rfilename=name, lfs=Of(sha256=sha), blob_id="", size=size)
        return Of(siblings=[big("a.safetensors", "sha-a", 1000), big("b.safetensors", "sha-b", 3000), big("c.safetensors", "sha-c", 500),
            big("m.gguf", "sha-m", 9000), Of(rfilename="config.json", lfs=None, blob_id="blob", size=20)])
`)
	write("lib/huggingface_hub/utils.py", `
import fnmatch
def filter_repo_objects(items, ignore_patterns, key):
    return [i for i in items if not any(fnmatch.fnmatch(key(i), p) for p in ignore_patterns)]
`)
	const cache = "m/.cache/huggingface/download/"
	write("m/a.safetensors", strings.Repeat("a", 1000))
	write(cache+"a.safetensors.metadata", "c1\nsha-a\n1\n")
	write("m/config.json", strings.Repeat("a", 20))
	write(cache+"config.json.metadata", "c0\nblob\n1\n")
	// The file of an older commit, and what there is of the new one.
	write("m/b.safetensors", strings.Repeat("a", 3000))
	write(cache+"b.safetensors.metadata", "c0\nsha-old\n1\n")
	write(cache+"x1.sha-b.0a1b.incomplete", strings.Repeat("a", 700))
	write(cache+"x2.sha-older.incomplete", strings.Repeat("a", 900))

	// The pod's cards: 5,000 bytes came before, and 1,200 come while it looks.
	const cards = "Inter-|   Receive  |  Transmit\n face |bytes    packets\n    lo: 777 1 0\n  eth0: %d 9 0\n"
	write("net", fmt.Sprintf(cards, 5000))
	write("net.later", fmt.Sprintf(cards, 6200))

	script, err := os.ReadFile(filepath.Join(root, "charts", "vllm", "files", "download-progress.py"))
	if err != nil {
		t.Fatal(err)
	}
	run := func(revision string) string {
		text := strings.NewReplacer("time.sleep(3)", "time.sleep(0.1)", "/proc/net/dev", dir+"/net").Replace(string(script))
		// The shell goes after a moment, and the script goes with it.
		cmd := exec.Command("sh", "-c", `"$0" - "$1/m" download --exclude=*.gguf <<EOF &
$2
EOF
sleep 2; mv "$1/net.later" "$1/net"; sleep 1`, python, dir, text)
		cmd.Env = []string{"PYTHONPATH=" + dir + "/lib", "MODEL_ID=o/M", "MODEL_REVISION=" + revision, "PATH=/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	if got, want := run("c1"), fmt.Sprintf("downloaded %d of %[3]d bytes\ndownloaded %[2]d of %[3]d bytes\n", 1000+20+700, 1000+20+1200, 1000+3000+500+20); got != want {
		t.Errorf("it says %q, not %q", got, want)
	}
	write("net.later", "")
	if got := run("c2"); got != "how far the download is cannot be told: AssertionError\n" {
		t.Errorf("without an answer it says %q", got)
	}
}
