package bump

import (
	"path"
	"regexp"
	"strings"
)

// The ways a chart names an image: the repository with its tag on a line below, and both in one line.
var (
	inValues = regexp.MustCompile(`(?m)(\w*(?:[rR]epository|[nN]ame|image): "?)([^"\s:]+)("?[ \t]*\n(?:[ \t]*#[^\n]*\n|[ \t]+(?:pullPolicy|imagePullPolicy|digest|sha|registry):[^\n]*\n)*[ \t]+\w*[tT]ag:[ \t]*"?)([^"\s]*)("?)`)
	inLine   = regexp.MustCompile(`((?:[a-z0-9-]+\.)*[a-z0-9-]+/[a-z0-9._/-]+):([A-Za-z0-9_][A-Za-z0-9._-]*[A-Za-z0-9])`)
)

// Tags are the tags that a chart gives its images, by the last part of the repository's name: a chart of the
// catalog names a copy of the image elsewhere. An empty tag is the chart's appVersion. An image with
// several tags is not in it.
func Tags(files []string, appVersion string) map[string]string {
	out := map[string]string{}
	put := func(repository, tag string) {
		if tag == "" {
			tag = appVersion
		}
		name := path.Base(repository)
		if was, ok := out[name]; ok && was != tag {
			tag = ""
		}
		out[name] = tag
	}
	for _, text := range files {
		for _, m := range inValues.FindAllStringSubmatch(text, -1) {
			put(m[2], m[4])
		}
		for _, m := range inLine.FindAllStringSubmatch(text, -1) {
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

// WithSubchart moves the images in a chart's values that had the tag of its subchart to the tag that the
// subchart's new version has. One that was given another tag on purpose, or that Renovate has moved, stays.
func WithSubchart(values string, before, after map[string]string) string {
	return inValues.ReplaceAllStringFunc(values, func(found string) string {
		m := inValues.FindStringSubmatch(found)
		name := path.Base(m[2])
		from, to := before[name], after[name]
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

// Versions changes the keys named version, such as airflowVersion, that had the version of an image which moved.
func Versions(values string, changes []Change) string {
	for _, c := range changes {
		if !strings.Contains(c.From, ".") {
			continue
		}
		line := regexp.MustCompile(`(?m)^(\s+\w*[vV]ersion: "?)` + regexp.QuoteMeta(c.From) + `("?)$`)
		values = line.ReplaceAllString(values, "${1}"+escape(c.To)+"${2}")
	}
	return values
}
