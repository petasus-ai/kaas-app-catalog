package registry

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"
)

const harbor = "harbor.example:32443/kaas-catalog/"

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"":                                  "",
		"  ":                                "",
		"harbor.example:32443/kaas-catalog": harbor,
		harbor:                              harbor,
		"localhost:5000/":                   "localhost:5000/",
		"registry.example/":                 "registry.example/",
	} {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"https://harbor.example/", "harbor example/", "harbor.example/a b/", "harbor.example/#x/", "/kaas-catalog/", "harbor.example//"} {
		if got, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) = %q, want an error", in, got)
		}
	}
}

const values = `# The app.
image:
  registry: quay.io # the official image
  repository: edgestack/postgres
  tag: 18-alpine
sidecar:
  image: {registry: "ghcr.io", repository: library/busybox, tag: "1.37"}
gitea:
  image:
    registry: 'docker.gitea.com'
    repository: gitea
# Not an image: no repository.
backup:
  registry: s3.example
# Not an image: an image as one string.
other:
  image: quay.io/x/y:1
`

func TestValues(t *testing.T) {
	out, n, err := Values([]byte(values), "harbor.example:32443/kaas-catalog")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(
		"registry: quay.io #", "registry: "+harbor+"quay.io #",
		`registry: "ghcr.io"`, `registry: "`+harbor+`ghcr.io"`,
		"registry: 'docker.gitea.com'", "registry: '"+harbor+"docker.gitea.com'",
	).Replace(values)
	if n != 3 || string(out) != want {
		t.Fatalf("%d registries\n%s\nwant\n%s", n, out, want)
	}
}

func TestValuesWithoutPrefixStayAsTheyAre(t *testing.T) {
	out, n, err := Values([]byte("image: {registry: '', repository: x}\n"), "")
	if err != nil || n != 0 || string(out) != "image: {registry: '', repository: x}\n" {
		t.Fatalf("%q, %d, %v", out, n, err)
	}
}

func TestValuesRefuse(t *testing.T) {
	for name, in := range map[string]string{
		"no registry":  "image: {registry: '', repository: x}\n",
		"a block":      "image:\n  registry: |\n    quay.io\n  repository: x\n",
		"not a string": "image: {registry: 5000, repository: x}\n",
		"not YAML":     "image: [\n",
	} {
		if out, _, err := Values([]byte(in), harbor); err == nil {
			t.Errorf("%s: %q, want an error", name, out)
		}
	}
}

func pack(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, name := range []string{"app/Chart.yaml", "app/values.yaml", "app/charts/sub/values.yaml"} {
		body, ok := files[name]
		if !ok {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func unpack(t *testing.T, pkg []byte) map[string]string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(pkg))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	out := map[string]string{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		out[h.Name] = string(body)
	}
}

func TestPackage(t *testing.T) {
	sub := "image: {registry: ghcr.io, repository: x}\n"
	in := map[string]string{
		"app/Chart.yaml":             "name: app\n",
		"app/values.yaml":            "image: {registry: quay.io, repository: x}\n",
		"app/charts/sub/values.yaml": sub,
	}
	pkg, n, err := Package(pack(t, in), harbor)
	if err != nil {
		t.Fatal(err)
	}
	got := unpack(t, pkg)
	if n != 1 || got["app/values.yaml"] != "image: {registry: "+harbor+"quay.io, repository: x}\n" ||
		got["app/charts/sub/values.yaml"] != sub || got["app/Chart.yaml"] != in["app/Chart.yaml"] {
		t.Fatalf("%d registries, %v", n, got)
	}

	same, n, err := Package(pack(t, in), "")
	if err != nil || n != 0 || !bytes.Equal(same, pack(t, in)) {
		t.Fatalf("without a prefix: %d, %v", n, err)
	}
	if _, _, err := Package(pack(t, map[string]string{"app/Chart.yaml": "name: app\n"}), harbor); err == nil {
		t.Fatal("a package without values.yaml: no error")
	}
}

// Values that begin with a registry without being an image's map get the prefix by their paths.
func TestValuesAtPaths(t *testing.T) {
	in := `trino:
  image:
    repository: reg.example.io/trinodb/trino # with its registry
    tag: "480"
  sidecars:
  - image: "quay.io/x/y:1"
operator:
  repo: ghcr.io
own:
  registry: quay.io
  repository: a/b
`
	paths := []string{"trino/image/repository", "trino/sidecars/0/image", "operator/repo"}
	out, n, err := Values([]byte(in), harbor, paths...)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("reg.example.io/trinodb", harbor+"reg.example.io/trinodb", "quay.io", harbor+"quay.io", "ghcr.io", harbor+"ghcr.io").Replace(in)
	if n != 4 || string(out) != want {
		t.Fatalf("%d registries\n%s\nwant\n%s", n, out, want)
	}
	for name, p := range map[string]string{
		"nothing there":      "trino/image/registry",
		"a map":              "trino/image",
		"no registry":        "trino/image/tag",
		"an image's own map": "own/registry",
	} {
		if _, _, err := Values([]byte(in), harbor, p); err == nil {
			t.Errorf("%s: %s passed", name, p)
		}
	}
}

func TestPackageReadsThePathsOfTheChart(t *testing.T) {
	in := map[string]string{
		"app/Chart.yaml":  "name: app\nannotations:\n  catalog.petasus.io/image-paths: |\n    sub/image\n",
		"app/values.yaml": "sub: {image: ghcr.io/x/y:1}\n",
	}
	pkg, n, err := Package(pack(t, in), harbor)
	if err != nil {
		t.Fatal(err)
	}
	if got := unpack(t, pkg)["app/values.yaml"]; n != 1 || got != "sub: {image: "+harbor+"ghcr.io/x/y:1}\n" {
		t.Fatalf("%d registries, %s", n, got)
	}
}

// An image at docker.io stays there, whichever way the values name it, and the others move.
func TestImagesOfDockerHubStay(t *testing.T) {
	in := `# the web server
image: {registry: docker.io, repository: langfuse/langfuse, tag: 4.106.0}
db:
  registry: quay.io
  repository: edgestack/postgres
worker: docker.io/langfuse/langfuse-worker
side: ghcr.io/acme/side
`
	want := strings.NewReplacer("registry: quay.io", "registry: harbor.example/kaas-catalog/quay.io",
		"side: ghcr.io", "side: harbor.example/kaas-catalog/ghcr.io").Replace(in)
	got, n, err := Values([]byte(in), "harbor.example/kaas-catalog", "worker", "side")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want || n != 2 {
		t.Errorf("%d changed:\n%s\nwant 2:\n%s", n, got, want)
	}
	for image, kept := range map[string]bool{
		"docker.io": true, "docker.io/library/sonarqube:26": true,
		"docker.io.example/x": false, "quay.io/petasus-ai/catalog/library/nginx:1": false,
	} {
		if Kept(image) != kept {
			t.Errorf("Kept(%s) is not %v", image, kept)
		}
	}
}
