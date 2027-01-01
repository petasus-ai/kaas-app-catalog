package bump

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"
)

// The ways a chart names an image: the repository with its tag on a line below, and both in one line.
var (
	inValues = regexp.MustCompile(`(?m)(\w*(?:[rR]epository|[nN]ame|image): "?)([^"\s:]+)("?[ \t]*\n(?:[ \t]*#[^\n]*\n|[ \t]+(?:pullPolicy|imagePullPolicy|digest|sha|registry):[^\n]*\n)*[ \t]+\w*[tT]ag:[ \t]*"?)([^"\s]*)("?)`)
	inLine   = regexp.MustCompile(`((?:[a-z0-9-]+\.)*[a-z0-9-]+/[a-z0-9._/-]+):([A-Za-z0-9_][A-Za-z0-9._-]*[A-Za-z0-9])`)
)

// File is a file of a chart, with the appVersion of the chart it is in. Values is for its values.yaml.
type File struct {
	Text, AppVersion string
	Values           bool
}

// Tags are the tags that a chart gives its images, by the last two parts of the repository's name and by the last
// alone: a chart of the catalog names a copy of the image elsewhere. An empty tag is the chart's appVersion. A
// name with several tags is not in it, such as controller where two makers have one.
func Tags(files []File) map[string]string {
	out := map[string]string{}
	put := func(repository, tag string) {
		for _, name := range []string{short(repository), path.Base(repository)} {
			if was, ok := out[name]; ok && was != tag {
				out[name] = ""
				continue
			}
			out[name] = tag
		}
	}
	for _, f := range files {
		for _, m := range inValues.FindAllStringSubmatch(f.Text, -1) {
			tag := strings.Trim(m[4], "'")
			if tag == "" {
				tag = f.AppVersion
			}
			put(m[2], tag)
		}
		if f.Values {
			for _, c := range named(f.Text) {
				if c[1] == "" {
					c[1] = f.AppVersion
				}
				put(c[0], c[1])
			}
		}
		for _, m := range inLine.FindAllStringSubmatch(f.Text, -1) {
			put(m[1], m[2])
		}
	}
	for name, tag := range out {
		if tag == "" {
			delete(out, name)
		}
	}
	return out
}

// named are the repositories in a chart's values, each with its tag, which may be lines away, or in a comment: then
// it is empty.
func named(values string) [][2]string {
	var all interface{}
	if err := yaml.Unmarshal([]byte(values), &all); err != nil {
		return nil
	}
	var out [][2]string
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch v := v.(type) {
		case map[string]interface{}:
			tag, is := v["tag"].(string)
			if repository, _ := v["repository"].(string); repository != "" && (is || v["tag"] == nil) {
				out = append(out, [2]string{repository, tag})
			}
			for _, x := range v {
				walk(x)
			}
		case []interface{}:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(all)
	return out
}

// short is the last two parts of a repository's name, as maker/app of docker.io/maker/app.
func short(repository string) string {
	dir, name := path.Split(repository)
	return path.Join(path.Base(dir), name)
}

// TagOf is the tag of an image in what Tags gives, and empty when that does not say it.
func TagOf(tags map[string]string, repository string) string {
	if tag, ok := tags[short(repository)]; ok {
		return tag
	}
	return tags[path.Base(repository)]
}

// ChartFiles are the values and the templates of the chart in a directory, and those of the charts below it.
func ChartFiles(dir string) ([]File, error) {
	// A directory comes before what is in it, and a chart's Chart.yaml is read when its directory comes.
	apps := map[string]string{}
	var out []File
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// A chart's own tests have made-up tags.
			if _, err := os.Stat(filepath.Join(filepath.Dir(file), "Chart.yaml")); err == nil && d.Name() == "tests" {
				return fs.SkipDir
			}
			apps[file] = apps[filepath.Dir(file)]
			data, err := os.ReadFile(filepath.Join(file, "Chart.yaml"))
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			var meta struct{ AppVersion string }
			if err := yaml.Unmarshal(data, &meta); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
			apps[file] = meta.AppVersion
			return nil
		}
		if !slices.Contains([]string{".yaml", ".yml", ".tpl"}, filepath.Ext(file)) {
			return nil
		}
		data, err := os.ReadFile(file)
		out = append(out, File{string(data), apps[filepath.Dir(file)], d.Name() == "values.yaml"})
		return err
	})
	return out, err
}

// WithSubchart moves the images in a chart's values that had the tag of its subchart to the tag that the
// subchart's new version has. One that was given another tag on purpose, or that Renovate has moved, stays.
func WithSubchart(values string, before, after map[string]string) string {
	return inValues.ReplaceAllStringFunc(values, func(found string) string {
		m := inValues.FindStringSubmatch(found)
		from, to := TagOf(before, m[2]), TagOf(after, m[2])
		if from == "" || to == "" || from == to {
			return found
		}
		tag, ok := Tag(m[4], Change{from, to})
		if !ok || strings.TrimPrefix(from, "v") == strings.TrimPrefix(to, "v") {
			return found
		}
		return m[1] + m[2] + m[3] + tag + m[5]
	})
}

var version = regexp.MustCompile(`(?m)^([ \t]*\w*[vV]ersion:[ \t]*"?)([^"\s]+\.[^"\s]+)("?[ \t]*)$`)

// Versions changes the keys named version, such as airflowVersion, that had the version of what moved: rayVersion
// 2.61.0 follows the tag 2.61.0-py312.
func Versions(values string, changes []Change) string {
	return version.ReplaceAllStringFunc(values, func(found string) string {
		m := version.FindStringSubmatch(found)
		for _, c := range changes {
			if to, ok := AppVersion(m[2], c); ok {
				return m[1] + to + m[3]
			}
		}
		return found
	})
}
