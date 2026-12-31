package catalog

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
	"github.com/petasus-ai/kaas-app-catalog/internal/templates"
)

const outside = "seaweedfs: {enabled: false}\ns3: {endpoint: 'https://s3.example.com/', region: eu-west-1, bucket: traces, secret: keys}\n"

// A release of the app seaweedfs becomes one of object-storage in place, as the stack llm-gateway does it:
// what it makes is the same, so nothing restarts.
func TestObjectStorageTakesOverSeaweedFS(t *testing.T) {
	t.Parallel()
	before, err := renderValkey(t, "seaweedfs", "buckets: [traces]")
	if err != nil {
		t.Fatal(err)
	}
	after, err := renderValkey(t, "object-storage", "seaweedfs: {buckets: [traces]}")
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Errorf("%d objects, they were %d", len(after), len(before))
	}
	for _, was := range before {
		is := named(after, was.Kind(), was.Name())
		if is == nil {
			t.Errorf("no %s %s", was.Kind(), was.Name())
		} else if was.Kind() != "Secret" && !reflect.DeepEqual(was, is) {
			t.Errorf("another %s %s:\n%v\nit was\n%v", was.Kind(), was.Name(), is, was)
		}
	}
}

func TestObjectStorageOutside(t *testing.T) {
	t.Parallel()
	inside, err := renderValkey(t, "object-storage", "seaweedfs: {buckets: [traces]}")
	if err != nil {
		t.Fatal(err)
	}
	objs, err := renderValkey(t, "object-storage", outside)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range objs {
		if o.Kind() != "ConfigMap" && o.Kind() != "Job" {
			t.Errorf("a %s, though the storage is outside", o.Kind())
		}
	}
	got := at(t, named(objs, "ConfigMap", "v-connection"), "data").(map[string]interface{})
	want := map[string]interface{}{"host": "s3.example.com", "port": "443", "endpoint": "https://s3.example.com", "region": "eu-west-1", "accessKeySecret": "keys"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("how to connect is %v, want %v", got, want)
	}
	// Whoever reads it need not know which of the two it is.
	for key := range at(t, named(inside, "ConfigMap", "v-connection"), "data").(map[string]interface{}) {
		if _, ok := got[key]; !ok {
			t.Errorf("no %s in v-connection", key)
		}
	}
	// Before anything changes, or a wrong key would take away the storage that ran until then.
	if hook := at(t, one(t, objs, "Job"), "metadata", "annotations", "helm.sh/hook"); hook != "pre-install,pre-upgrade" {
		t.Errorf("the check runs at %v", hook)
	}
	for text, want := range map[string]string{
		"seaweedfs: {enabled: false}":                                            "s3.endpoint",
		strings.Replace(outside, "https://s3.example.com/", "s3.example.com", 1): "s3.endpoint",
		strings.Replace(outside, "example.com/", "example.com/traces", 1):        "s3.endpoint",
		strings.Replace(outside, "https://", "https://me:pass@", 1):              "s3.endpoint",
		strings.Replace(outside, "bucket: traces", "bucket: Traces", 1):          "s3.bucket",
		strings.Replace(outside, "secret: keys", "secret: ''", 1):                "s3.secret",
		strings.Replace(outside, "region: eu-west-1", "region: ''", 1):           "s3.region",
	} {
		if _, err := renderValkey(t, "object-storage", text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want an error about %s", text, err, want)
		}
	}
}

// What the check says of a storage, with a stand-in for it. The first refusal ends the check, and the
// keys are in nothing it says.
func TestObjectStorageCheck(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("no curl")
	}
	refusal := func(status int, code string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.WriteHeader(status)
			fmt.Fprintf(w, "<Error><Code>%s</Code><Message>No.</Message></Error>", code)
		}
	}
	for name, tc := range map[string]struct {
		refuse map[string]func(http.ResponseWriter)
		env    string
		ok     bool
		want   string
	}{
		"all is well":        {nil, "", true, "It can be used."},
		"no secret":          {nil, "SECRET_KEY=", false, "the Secret keys is not in this project"},
		"no bucket":          {map[string]func(http.ResponseWriter){"PUT": refusal(404, "NoSuchBucket")}, "", false, "writing a file answered 404 NoSuchBucket. No. Make the bucket traces"},
		"a wrong key":        {map[string]func(http.ResponseWriter){"PUT": refusal(403, "InvalidAccessKeyId")}, "", false, "does not know the accessKey"},
		"a wrong secret key": {map[string]func(http.ResponseWriter){"PUT": refusal(403, "SignatureDoesNotMatch")}, "", false, "See the secretKey"},
		"another region":     {map[string]func(http.ResponseWriter){"PUT": refusal(400, "AuthorizationHeaderMalformed")}, "", false, "another region than eu-west-1"},
		"no reading":         {map[string]func(http.ResponseWriter){"GET": refusal(403, "AccessDenied")}, "", false, "reading the file answered 403"},
		"no listing":         {map[string]func(http.ResponseWriter){"LIST": refusal(403, "AccessDenied")}, "", false, "listing the files answered 403"},
		"no deleting":        {map[string]func(http.ResponseWriter){"DELETE": refusal(403, "AccessDenied")}, "", true, "deleting answered 403 AccessDenied"},
		"a web page":         {map[string]func(http.ResponseWriter){"GET": func(w http.ResponseWriter) { fmt.Fprint(w, "<html>") }}, "", false, "something else than what was written"},
		"nobody there":       {nil, "ENDPOINT=http://127.0.0.1:1", false, "http://127.0.0.1:1 cannot be reached"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string][]byte{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if auth := r.Header.Get("Authorization"); !strings.Contains(auth, `Credential=me"\/`) || !strings.Contains(auth, "/eu-west-1/s3/") {
					t.Errorf("signed as %s", auth)
				}
				method := r.Method
				if r.URL.Query().Get("list-type") == "2" {
					method = "LIST"
					if r.URL.Query().Get("prefix") != "events/" {
						t.Errorf("lists %q", r.URL.Query().Get("prefix"))
					}
				} else if !strings.HasPrefix(r.URL.Path, "/traces/events/petasus-check-") {
					t.Errorf("%s of %s", method, r.URL.Path)
				}
				if refuse := tc.refuse[method]; refuse != nil {
					refuse(w)
					return
				}
				switch method {
				case "PUT":
					files[r.URL.Path], _ = io.ReadAll(r.Body)
				case "GET":
					_, _ = w.Write(files[r.URL.Path])
				case "LIST":
					fmt.Fprint(w, "<ListBucketResult></ListBucketResult>")
				case "DELETE":
					delete(files, r.URL.Path)
					w.WriteHeader(http.StatusNoContent)
				}
			}))
			defer srv.Close()
			cmd := exec.Command("sh", "../../charts/object-storage/files/check.sh")
			cmd.Env = append(os.Environ(), "WORK="+t.TempDir(), "WAIT=0", "ENDPOINT="+srv.URL, "REGION=eu-west-1", "BUCKET=traces",
				"PREFIX=events/", "SECRET=keys", "CA_CONFIGMAP=", `ACCESS_KEY=me"\`, "SECRET_KEY=very-secret", "no_proxy=*")
			if tc.env != "" {
				cmd.Env = append(cmd.Env, tc.env)
			}
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok || !strings.Contains(string(out), tc.want) {
				t.Errorf("%v, want %v and %q:\n%s", err, tc.ok, tc.want, out)
			}
			if strings.Contains(string(out), "very-secret") {
				t.Errorf("it says the key:\n%s", out)
			}
		})
	}
}

// Langfuse's files are in a SeaweedFS of the stack, or in a bucket outside.
func TestLLMGatewayStorage(t *testing.T) {
	t.Parallel()
	c := load(t)
	var tpl *templates.Template
	for _, v := range c.Templates {
		if strings.HasPrefix(v.Name(), "llm-gateway-") {
			tpl = v
		}
	}
	if tpl == nil {
		t.Fatal("no template llm-gateway")
	}
	external := func(more values) values {
		out := values{"builtInStorage": false, "s3Endpoint": "http://10.0.0.5:9000", "s3Region": "eu-west-1", "s3Bucket": "traces", "s3Secret": "keys"}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	for name, tc := range map[string]struct {
		samples                       values
		server                        bool
		endpoint, region, bucket, key string
		ca                            interface{}
	}{
		"as it comes": {nil, true, "http://seaweedfs.llm-gateway.svc:8333", "us-east-1", "langfuse", "seaweedfs", nil},
		// What was entered for the storage outside may stay when one goes back.
		"back":    {external(values{"builtInStorage": true, "s3CaConfigMap": "ca"}), true, "http://seaweedfs.llm-gateway.svc:8333", "us-east-1", "langfuse", "seaweedfs", nil},
		"outside": {external(nil), false, "http://10.0.0.5:9000", "eu-west-1", "traces", "keys", nil},
		"own CA":  {external(values{"s3CaConfigMap": "ca"}), false, "http://10.0.0.5:9000", "eu-west-1", "traces", "keys", "ca"},
	} {
		t.Run(name, func(t *testing.T) {
			rendered, err := c.RenderTemplate(tpl, catalog.SampleValues, tc.samples)
			if err != nil {
				t.Fatal(err)
			}
			objs := map[string][]charts.Object{}
			for _, r := range rendered {
				objs[r.Task.Name] = r.Objects
			}
			if server := named(objs["storage"], "StatefulSet", "seaweedfs") != nil; server != tc.server {
				t.Errorf("a SeaweedFS: %v, want %v", server, tc.server)
			}
			for _, name := range []string{"langfuse", "langfuse-worker"} {
				pod := at(t, named(objs["langfuse"], "Deployment", name), "spec", "template", "spec")
				box := at(t, pod, "containers", 0)
				vars, secrets := env(t, box), secretEnv(t, box)
				for _, use := range []string{"EVENT", "MEDIA"} {
					prefix := "LANGFUSE_S3_" + use + "_UPLOAD_"
					got := fmt.Sprint(vars[prefix+"ENDPOINT"], " ", vars[prefix+"REGION"], " ", vars[prefix+"BUCKET"], " ", secrets[prefix+"ACCESS_KEY_ID"])
					if want := fmt.Sprint(tc.endpoint, " ", tc.region, " ", tc.bucket, " ", tc.key); !strings.HasPrefix(got, want) {
						t.Errorf("%s keeps %s in %s, want %s", name, use, got, want)
					}
				}
				var ca interface{}
				if vars["NODE_EXTRA_CA_CERTS"] != nil {
					ca = at(t, pod, "volumes", 0, "configMap", "name")
				}
				if ca != tc.ca {
					t.Errorf("%s trusts the authority of %v, want %v", name, ca, tc.ca)
				}
			}
		})
	}
	if _, err := c.RenderTemplate(tpl, catalog.SampleValues, values{"builtInStorage": false}); err == nil || !strings.Contains(err.Error(), "s3.endpoint") {
		t.Errorf("a storage outside without an address: %v", err)
	}
}
