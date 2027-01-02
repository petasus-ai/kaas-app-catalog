package bump

import (
	"reflect"
	"strings"
	"testing"
)

func TestAppVersionFollowsTheTag(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		app, from, to, want string
	}{
		{"9.2.2", "9.2.2-alpine", "9.2.3-alpine", "9.2.3"},
		{"1.11.0", "v1.11.0", "v1.12.0", "1.12.0"},
		{"v1.11.0", "1.11.0", "1.12.0", "v1.12.0"},
		{"1.40.2", "distroless-v1.40.2", "distroless-v1.41.0", "1.41.0"},
		{"18", "18-alpine", "19-alpine", "19"},
		{"18.7", "18.7-202612280809-standard-trixie", "18.8-202612280809-standard-trixie", "18.8"},
		// Another image of the chart, and a version that is only a part of a number.
		{"9.2.2", "v1.100.0", "v1.101.1", ""},
		{"1.1", "v0.21.1", "v0.22.0", ""},
		{"18", "1.18.2", "1.19.0", ""},
		{"8", "3.8.0", "3.9.0", ""},
		// The other parts of the tag changed too: nobody can say what it means.
		{"9.2.2", "9.2.2-alpine", "9.2.3-trixie", ""},
		{"", "9.2.2", "9.2.3", ""},
	} {
		got, ok := AppVersion(c.app, Change{c.from, c.to})
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s after %s became %s: %q, %v, want %q", c.app, c.from, c.to, got, ok, c.want)
		}
	}
}

func TestNoticeChangesTheChartsOwnEntry(t *testing.T) {
	t.Parallel()
	const text = `- charts/grove/charts/grove-charts: Grove's official Helm chart v0.2.1-beta1
  (https://github.com/ai-dynamo/grove), without 0.2.1-beta10.
- charts/cloudnative-pg/charts/cloudnative-pg and plugin-barman-cloud: official Helm
  charts 0.30.0 and 0.9.0 (https://example.org).
- charts/kagent/charts/kagent and charts/kagent-crds/charts/kagent-crds: kagent's charts
  0.10.7 (https://example.org), not 10.10.7.

It also has 0.9.0.
`
	got := Notice(text, "grove", Change{"v0.2.1-beta1", "v0.2.2"})
	got = Notice(got, "cloudnative-pg", Change{"0.9.0", "0.10.0"})
	got = Notice(got, "kagent-crds", Change{"0.10.7", "0.10.8"})
	got = Notice(got, "kagent", Change{"0.10.7", "0.10.8"})
	want := strings.NewReplacer("chart v0.2.1-beta1\n", "chart v0.2.2\n", "and 0.9.0 (", "and 0.10.0 (", "  0.10.7 (", "  0.10.8 (").Replace(text)
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRaise(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		version string
		minor   bool
		want    string
	}{{"1.0.9", false, "1.0.10"}, {"1.2.3", true, "1.3.0"}, {"0.1.4", false, "0.1.5"}, {"1.0", false, ""}} {
		if got, err := Raise(c.version, c.minor); got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s, minor %v: %q, %v, want %q", c.version, c.minor, got, err, c.want)
		}
	}
	if !(Change{"v1.9.0", "v2.0.0"}).Major() || (Change{"1.9.0", "1.10.0"}).Major() || (Change{"a", "b"}).Major() {
		t.Error("Major is wrong")
	}
}

func TestChangesAreTheValuesThatDiffer(t *testing.T) {
	t.Parallel()
	before := "image:\n  registry: quay.io\n  tag: \"1.0\"\nother: a\n- image: ${IMAGE_REGISTRY}docker.io/a/b:1.0-x\nversion: 2\n"
	after := strings.NewReplacer(`"1.0"`, `"1.1"`, "b:1.0-x", "b:1.1-x").Replace(before)
	if got, want := Changes(before, after), []Change{{"1.0", "1.1"}, {"1.0-x", "1.1-x"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := Changes(before, after+"more: 1\n"); got != nil {
		t.Errorf("a file with other lines gave %v", got)
	}
}

func TestChartYAML(t *testing.T) {
	t.Parallel()
	text := "name: a\nversion: 1.0.0\nappVersion: \"2.0\"\ndependencies:\n- name: postgresql\n  version: 1.1.0\n  condition: x\n- name: postgresql-ha\n  version: 1.1.0\n"
	text, err := Set(text, "version", "1.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if text, err = Set(text, "appVersion", "2.1"); err != nil {
		t.Fatal(err)
	}
	if text, err = Dependency(text, "postgresql", "1.1.1"); err != nil {
		t.Fatal(err)
	}
	want := "name: a\nversion: 1.0.1\nappVersion: \"2.1\"\ndependencies:\n- name: postgresql\n  version: 1.1.1\n  condition: x\n- name: postgresql-ha\n  version: 1.1.0\n"
	if text != want {
		t.Errorf("got\n%s\nwant\n%s", text, want)
	}
	if _, err := Set(text, "missing", "1"); err == nil {
		t.Error("a key that is not there was set")
	}
	if _, err := Dependency(text, "missing", "1"); err == nil {
		t.Error("a dependency that is not there was set")
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	c := Change{"v2.44.2", "v2.44.3"}
	url, err := URL("https://x.example/a-2.44.2/a-v2.44.2.tgz", c)
	if err != nil || url != "https://x.example/a-2.44.3/a-v2.44.3.tgz" {
		t.Errorf("%s, %v", url, err)
	}
	if url, err := URL("oci://x.example/a", c); err != nil || url != "oci://x.example/a" {
		t.Errorf("%s, %v", url, err)
	}
	if _, err := URL("https://x.example/latest.tgz", c); err == nil {
		t.Error("an address without the version was taken")
	}
	text, err := Listed("  url: u1\n  sha256: s1\n", "u1", "u2", "s1", "s2")
	if err != nil || text != "  url: u2\n  sha256: s2\n" {
		t.Errorf("%q, %v", text, err)
	}
}

func TestTemplates(t *testing.T) {
	t.Parallel()
	tasks := "      app: valkey\n      version: 1.1.0\n---\n      app: valkey-cluster\n      version: 1.1.0\n---\n      app: valkey\n      version: 1.1.0\n"
	got, ok := Task(tasks, "valkey", Change{"1.1.0", "1.1.1"})
	want := "      app: valkey\n      version: 1.1.1\n---\n      app: valkey-cluster\n      version: 1.1.0\n---\n      app: valkey\n      version: 1.1.1\n"
	if !ok || got != want {
		t.Errorf("%v, got\n%s", ok, got)
	}
	if _, ok := Task(tasks, "gitea", Change{"1.1.0", "1.1.1"}); ok {
		t.Error("an app that is not installed changed the template")
	}

	names := "`a-1.0.1` a-1.0.17 a-1.0.1. my-a-1.0.1 a-1.0.1.2 a-1.0.1"
	if got, want := Name(names, "a-1.0.1", "a-1.0.2"), "`a-1.0.2` a-1.0.17 a-1.0.2. my-a-1.0.1 a-1.0.1.2 a-1.0.2"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	table := "| `a-1.0.2` | `valkey` (twice) 1.1.0, `valkey-cluster` 1.1.0 | x |\n| `b-1.0.0` | `valkey` 1.1.0 | x |"
	wantTable := "| `a-1.0.2` | `valkey` (twice) 1.1.1, `valkey-cluster` 1.1.0 | x |\n| `b-1.0.0` | `valkey` 1.1.0 | x |"
	if got := Row(table, "a-1.0.2", "valkey", Change{"1.1.0", "1.1.1"}); got != wantTable {
		t.Errorf("got\n%s", got)
	}
}

// The catalog names copies of the images of a chart of others, which have to be of that chart's version.
func TestImagesFollowTheSubchart(t *testing.T) {
	t.Parallel()
	before := Tags([]File{{Text: "image:\n  repository: docker.io/maker/app\n  # The appVersion.\n  tag: \"\"\nside:\n  repository: side\n  pullPolicy: Always\n  tag: 2.0.0\n" +
		"twice:\n  repository: odd\n  tag: 1\nagain:\n  repository: odd\n  tag: 2\n", AppVersion: "v1.0.0"},
		// A chart below it has an image of the same last name, and its own appVersion.
		{Text: "image:\n  repository: docker.io/maker/controller\n  tag: ''\n", AppVersion: "v1.0.0"},
		{Text: "image:\n  repository: docker.io/part/controller\n  # tag: \"\"\n", AppVersion: "0.3.0", Values: true}})
	if want := map[string]string{"app": "v1.0.0", "maker/app": "v1.0.0", "side": "2.0.0", "maker/controller": "v1.0.0", "part/controller": "0.3.0"}; !reflect.DeepEqual(before, want) {
		t.Fatalf("got %v, want %v", before, want)
	}
	after := map[string]string{"app": "v1.1.0", "side": "2.0.1", "maker/controller": "v1.1.0", "part/controller": "0.4.0"}
	values := "app:\n  registry: quay.io\n  repository: petasus-ai/catalog/maker/app\n  tag: \"1.0.0-slim\"\nside:\n  repository: quay.io/x/side\n  tag: 3.0.0\nown:\n  repository: quay.io/x/own\n  tag: 2.0.0\npart:\n  repository: docker.io/part/controller\n  tag: 0.3.0\n"
	want := strings.NewReplacer("1.0.0-slim", "1.1.0-slim", "0.3.0", "0.4.0").Replace(values)
	if got := WithSubchart(values, before, after); got != want {
		t.Errorf("got\n%s", got)
	}
}

// A chart may say the version of its image once more, at the top of its values too, and without the rest of the tag.
func TestVersionsFollowTheImage(t *testing.T) {
	t.Parallel()
	before := "version: \"2.61.0\"\nrayVersion: 2.61.0\n\na:\n  airflowVersion: \"3.4.1\"\n  otherVersion: 3.4.10\n  tagVersion: v3.4.1\n  defaultVersion: \"11.8\"\n  keyVersion: 1\n"
	want := strings.NewReplacer("2.61.0", "2.62.0", "3.4.1\"", "3.4.2\"", "v3.4.1\n", "v3.4.2\n").Replace(before)
	if got := Versions(before, []Change{{"2.61.0-py312", "2.62.0-py312"}, {"3.4.1", "3.4.2"}, {"11.8.10", "11.8.11"}, {"1.30.9", "1.31.0"}}); got != want {
		t.Errorf("got\n%s", got)
	}
}
