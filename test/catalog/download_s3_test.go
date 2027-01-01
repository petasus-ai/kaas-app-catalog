package catalog

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fromS3 = `model:
  id: support
  revision: sha256:0928d8131343fb95c5eadc5b8c3527902e430cf5cc0d578b795940aebd6ff088
  s3: {uri: "s3://models/support/", endpoint: "https://s3.example.com", accessKeySecret: {name: bucket-key}}
`

func TestModelFromS3(t *testing.T) {
	t.Parallel()
	script := downloadS3(t)
	other, err := os.ReadFile(filepath.Join(root, "charts", "dynamo-model", "files", "download-s3.py"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(script, other) {
		t.Error("charts/dynamo-model/files/download-s3.py is not the one of charts/vllm any more")
	}
	container := func(chart, text string) interface{} {
		if chart == "vllm" {
			return at(t, one(t, rendered(t, text), "Deployment"), "spec", "template", "spec", "initContainers", 0)
		}
		return at(t, component(t, mustDynamo(t, text), "decode"), "podTemplate", "spec", "initContainers", 0)
	}
	arguments := func(c interface{}) string {
		var out []string
		for _, a := range at(t, c, "args").([]interface{})[1:] {
			out = append(out, a.(string))
		}
		return strings.Join(out, " ")
	}
	for _, chart := range []string{"vllm", "dynamo-model"} {
		c := container(chart, fromS3)
		if at(t, c, "name") != "download" || strings.TrimSpace(at(t, c, "args", 0).(string)) != strings.TrimSpace(string(script)) {
			t.Errorf("%s: the download is %v", chart, at(t, c, "args", 0))
		}
		if got := arguments(c); !strings.HasPrefix(got, "/models/support ") || !strings.Contains(got, "--exclude=*.gguf") {
			t.Errorf("%s: the arguments are %s", chart, got)
		}
		if got := secretEnv(t, c); got["AWS_ACCESS_KEY_ID"] != "bucket-key/accessKey" || got["AWS_SECRET_ACCESS_KEY"] != "bucket-key/secretKey" {
			t.Errorf("%s: the key is %v", chart, got)
		}
		env := map[string]interface{}{}
		for _, e := range at(t, c, "env").([]interface{}) {
			env[at(t, e, "name").(string)] = at(t, e, "value")
		}
		if env["MODEL_S3_URI"] != "s3://models/support/" || env["MODEL_S3_ENDPOINT"] != "https://s3.example.com" || !strings.HasPrefix(env["MODEL_REVISION"].(string), "sha256:") {
			t.Errorf("%s: the variables are %v", chart, env)
		}
		if got := secretEnv(t, container(chart, strings.Replace(fromS3, ", accessKeySecret: {name: bucket-key}", "", 1))); len(got) > 0 {
			t.Errorf("%s: without a Secret the key is %v", chart, got)
		}
	}
	// Each revision has a folder of its own on a shared volume, without a colon.
	shared := fromS3 + "persistence: {sharedStorageClass: fast}\n"
	const folder = "/models/support@sha256-0928d8131343fb95c5eadc5b8c3527902e430cf5cc0d578b795940aebd6ff088"
	if got := arguments(container("vllm", shared)); !strings.HasPrefix(got, folder+" --lock ") {
		t.Errorf("on a shared volume the arguments are %s", got)
	}
	if got := argsOf(t, rendered(t, shared), "m"); got[0] != folder {
		t.Errorf("vLLM reads %s", got[0])
	}
	for text, refusal := range map[string]string{
		"model: {s3: {uri: 'https://s3.example.com/models'}}":                                                             "model.s3.uri is s3://",
		"model: {s3: {uri: 's3://models/$(HOME)'}}":                                                                       "model.s3.uri is s3://",
		"model: {s3: {uri: 's3://models/m'}, trustRemoteCode: true, revision: " + commit + "}":                            "not for one of S3",
		fromS3 + "versions: {other: {enabled: true, values: {model: {revision: main}}}}\npersistence: {existingClaim: c}": "other revisions of support",
	} {
		if _, err := renderVLLM(t, text); err == nil || !strings.Contains(err.Error(), refusal) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func downloadS3(t *testing.T) []byte {
	t.Helper()
	script, err := os.ReadFile(filepath.Join(root, "charts", "vllm", "files", "download-s3.py"))
	if err != nil {
		t.Fatal(err)
	}
	return script
}

// As much of boto3 as the script asks for. A bucket is a directory, and an ETag the text of the file.
const fakeS3 = `
import os, shutil
from botocore.exceptions import ClientError
ROOT = os.environ["FAKE"]
def no(code, status, **more):
    raise ClientError({"Error": {"Code": code, **more}, "ResponseMetadata": {"HTTPStatusCode": status}})
class Client:
    def __init__(self, region_name, aws_access_key_id, **_):
        self.region, self.key = region_name, aws_access_key_id
    def get_paginator(self, name):
        assert name == "list_objects_v2"
        return self
    def paginate(self, Bucket, Prefix):
        if self.region != "kr-1": no("AuthorizationHeaderMalformed", 400, Region="kr-1")
        if self.key != "me": no("AccessDenied", 403)
        if not os.path.isdir(f"{ROOT}/{Bucket}"): no("NoSuchBucket", 404)
        for at, _, names in os.walk(f"{ROOT}/{Bucket}"):
            for name in names:
                path = os.path.join(at, name)
                key = os.path.relpath(path, f"{ROOT}/{Bucket}")
                if key.startswith(Prefix):
                    with open(path) as f: yield {"Contents": [{"Key": key, "Size": os.path.getsize(path), "ETag": '"' + f.read() + '"'}]}
        yield {}
    def download_file(self, bucket, key, path, Callback, Config):
        print("gets", key)
        shutil.copyfile(f"{ROOT}/{bucket}/{key}", path)
        Callback(os.path.getsize(path))
        if os.environ.get("CHANGES"):
            with open(f"{ROOT}/{bucket}/{key}", "a") as f: f.write("!")
class Session:
    def client(self, _, config=None, endpoint_url=None, aws_secret_access_key=None, **values): return Client(**values)
`

func TestDownloadFromS3(t *testing.T) {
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
	write("lib/boto3/__init__.py", "from . import session\n")
	write("lib/boto3/session.py", fakeS3)
	write("lib/boto3/s3/__init__.py", "")
	write("lib/boto3/s3/transfer.py", "class TransferConfig:\n    def __init__(self, **_): pass\n")
	write("lib/botocore/__init__.py", "UNSIGNED = object()\n")
	write("lib/botocore/config.py", "class Config:\n    def __init__(self, **_): pass\n")
	write("lib/botocore/exceptions.py", `
class BotoCoreError(Exception): pass
class ClientError(Exception):
    def __init__(self, response): self.response = response
`)
	write("s3/models/support/config.json", "{}")
	write("s3/models/support/a.safetensors", "aaaa")
	write("s3/models/support/more/b.txt", "bbb")
	write("s3/models/support/old.bin", "bin")
	write("s3/models/support-2/config.json", "other")
	script := string(downloadS3(t))

	run := func(want string, more ...string) string {
		t.Helper()
		cmd := exec.Command(python, "-c", strings.Replace(script, "/dev/termination-log", dir+"/said", 1), dir+"/volume/support", "--lock", "--exclude=*.bin")
		cmd.Env = append([]string{"PYTHONPATH=" + dir + "/lib", "FAKE=" + dir + "/s3", "PATH=/usr/bin:/bin", "MODEL_S3_URI=s3://models/support", "AWS_ACCESS_KEY_ID=me",
			"PYTHONDONTWRITEBYTECODE=1"}, more...)
		out, err := cmd.CombinedOutput()
		said, _ := os.ReadFile(filepath.Join(dir, "said"))
		_ = os.Remove(filepath.Join(dir, "said"))
		if (err != nil) != (want != "") || !strings.Contains(string(said), want) {
			t.Errorf("%v: %v, it says %q: %s", more, err, said, out)
		}
		return string(out)
	}
	has := func(want string) {
		t.Helper()
		var names []string
		_ = filepath.WalkDir(filepath.Join(dir, "volume", "support"), func(path string, d os.DirEntry, _ error) error {
			if !d.IsDir() {
				name, _ := filepath.Rel(filepath.Join(dir, "volume", "support"), path)
				names = append(names, name)
			}
			return nil
		})
		if got := strings.Join(names, " "); got != want {
			t.Errorf("the volume has %s, not %s", got, want)
		}
	}

	run("the access key may not read it", "AWS_ACCESS_KEY_ID=you")
	run("it needs an access key", "AWS_ACCESS_KEY_ID=")
	run("has no bucket", "MODEL_S3_URI=s3://nothing/support")
	run("has no files", "MODEL_S3_URI=s3://models/nothing")
	run("not those that were checked", "MODEL_REVISION=sha256:00")
	if out := run(""); !strings.Contains(out, "downloaded 0 of 9 bytes") || !strings.HasSuffix(out, "downloaded 9 of 9 bytes\n") || strings.Count(out, "gets ") != 3 {
		t.Errorf("the first download says %s", out)
	}
	has(".downloaded .s3/files.json a.safetensors config.json more/b.txt")
	if out := run(""); !strings.Contains(out, "is on the volume") {
		t.Errorf("the second start says %s", out)
	}
	// Another revision: what is the same stays, and what is gone goes.
	write("s3/models/support/c.safetensors", "cc")
	if err := os.Remove(filepath.Join(dir, "s3/models/support/a.safetensors")); err != nil {
		t.Fatal(err)
	}
	if out := run("", "MODEL_REVISION=later"); strings.Count(out, "gets ") != 1 || !strings.Contains(out, "gets support/c.safetensors") {
		t.Errorf("the next revision says %s", out)
	}
	has(".downloaded .s3/files.json c.safetensors config.json more/b.txt")
	write("s3/models/support/d.txt", "d")
	run("changed while they were downloaded", "MODEL_REVISION=last", "CHANGES=1")
	has(".s3/files.json c.safetensors config.json d.txt more/b.txt")

	// inspect.py of the repository kubesphere has to find the same sum, and has the same test.
	cmd := exec.Command(python, "-c", "import sys\nexec(sys.argv[1].split('if __name__')[0])\nprint(revision_of({'b/\\u00fc.txt': (3, 'e-2'), 'a': (1, 'x')}))", script)
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "sha256:0928d8131343fb95c5eadc5b8c3527902e430cf5cc0d578b795940aebd6ff088\n" {
		t.Errorf("%v: the sum is %s", err, out)
	}
}
