// Package bump has the changes of text that a new version of another's chart or image brings with it: the next
// versions of the catalog's charts and stack templates, and the places that name them (hack/bump). It changes
// the files' lines and never writes a file anew, so that their comments stay.
package bump

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// Change is a version that became another.
type Change struct{ From, To string }

// Major says whether the first number changed.
func (c Change) Major() bool {
	from, err := semver.NewVersion(c.From)
	if err != nil {
		return false
	}
	to, err := semver.NewVersion(c.To)
	return err == nil && from.Major() != to.Major()
}

// Raise is the next version: the next patch, or the next minor.
func Raise(version string, minor bool) (string, error) {
	v, err := semver.StrictNewVersion(version)
	if err != nil {
		return "", fmt.Errorf("the version %q: %w", version, err)
	}
	if minor {
		return v.IncMinor().String(), nil
	}
	return v.IncPatch().String(), nil
}

// part finds the version in a longer text, such as 9.2.2 in v9.2.2-alpine, where no number goes on before or after it.
func part(text, version string) (before, after string, ok bool) {
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		return "", "", false
	}
	for start := 0; ; {
		i := strings.Index(text[start:], version)
		if i < 0 {
			return "", "", false
		}
		i += start
		before, after = text[:i], text[i+len(version):]
		if !goesOn.MatchString(after) && !comes.MatchString(before) {
			return before, after, true
		}
		start = i + 1
	}
}

var (
	goesOn = regexp.MustCompile(`^(\d|\.\d)`)
	comes  = regexp.MustCompile(`(\d|\d\.)$`)
)

// AppVersion is the appVersion after the change of an image's tag or of a subchart's version, if it is that
// version: 9.2.2 follows 9.2.2-alpine to 9.2.3-alpine. It is false for one that the change does not say.
func AppVersion(app string, c Change) (string, bool) {
	before, after, ok := part(c.From, app)
	if !ok || (before != "" && before != "v" && !strings.HasSuffix(before, "-") && !strings.HasSuffix(before, "-v")) {
		return "", false
	}
	to, ok := strings.CutPrefix(c.To, before)
	if !ok {
		// Some makers begin to write the v, or stop.
		if before != "" && before != "v" {
			return "", false
		}
		to = strings.TrimPrefix(c.To, "v")
	}
	to, ok = strings.CutSuffix(to, after)
	if !ok || to == "" {
		return "", false
	}
	if strings.HasPrefix(app, "v") {
		to = "v" + strings.TrimPrefix(to, "v")
	}
	return to, true
}

// Tag is the tag after the change of the version in it, its other parts as they are.
func Tag(tag string, c Change) (string, bool) {
	before, after, ok := part(tag, c.From)
	if !ok || c.From == c.To {
		return "", false
	}
	return before + strings.TrimPrefix(c.To, "v") + after, true
}

var (
	scalar  = regexp.MustCompile(`^\s*(?:- )?[\w.-]+:\s+"?([^"\s]+)"?\s*$`)
	oneLine = regexp.MustCompile(`(?:[a-z0-9-]+\.)+[a-z]+/[a-z0-9._/-]+:([A-Za-z0-9_][A-Za-z0-9._-]*)`)
)

// Changes are the values that differ between two texts with the same lines, as Renovate leaves a file: it
// replaces a version and nothing else. Of an image in one line it is the tag.
func Changes(before, after string) []Change {
	from, to := strings.Split(before, "\n"), strings.Split(after, "\n")
	if len(from) != len(to) {
		return nil
	}
	value := func(line string) string {
		if m := oneLine.FindStringSubmatch(line); m != nil {
			return m[1]
		}
		if m := scalar.FindStringSubmatch(line); m != nil {
			return m[1]
		}
		return ""
	}
	var out []Change
	seen := map[Change]bool{}
	for i := range from {
		if from[i] == to[i] {
			continue
		}
		c := Change{value(from[i]), value(to[i])}
		if c.From != "" && c.To != "" && c.From != c.To && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// Set replaces the value of a key at the top of a YAML file, and keeps the quotes.
func Set(text, key, value string) (string, error) {
	line := regexp.MustCompile(`(?m)^(` + regexp.QuoteMeta(key) + `:\s+"?)[^"\s]+("?)`)
	if len(line.FindAllString(text, -1)) != 1 {
		return "", fmt.Errorf("it has no one line %s", key)
	}
	return line.ReplaceAllString(text, "${1}"+escape(value)+"${2}"), nil
}

func escape(s string) string { return strings.ReplaceAll(s, "$", "$$") }

// Dependency gives the dependency of a Chart.yaml its version.
func Dependency(text, name, version string) (string, error) {
	line := regexp.MustCompile(`(?m)^(\s*- name: ` + regexp.QuoteMeta(name) + `\n\s+version: "?)[^"\s]+("?)`)
	if len(line.FindAllString(text, -1)) != 1 {
		return "", fmt.Errorf("it has no one dependency %s", name)
	}
	return line.ReplaceAllString(text, "${1}"+escape(version)+"${2}"), nil
}

// Listed changes the address and the digest of a subchart in its list (internal/vendored).
func Listed(text, url, newURL, sha, newSHA string) (string, error) {
	if strings.Count(text, "url: "+url+"\n") != 1 || strings.Count(text, sha) != 1 {
		return "", fmt.Errorf("it does not have %s and its sha256 once", url)
	}
	text = strings.Replace(text, "url: "+url+"\n", "url: "+newURL+"\n", 1)
	return strings.Replace(text, sha, newSHA, 1), nil
}

// URL is the address of a package's new version: each place that had the former one has the new one.
func URL(url string, c Change) (string, error) {
	if strings.HasPrefix(url, "oci://") {
		return url, nil
	}
	from, to := strings.TrimPrefix(c.From, "v"), strings.TrimPrefix(c.To, "v")
	if !strings.Contains(url, from) {
		return "", fmt.Errorf("%s does not have the version %s in it: set url and sha256 by hand", url, c.From)
	}
	return strings.ReplaceAll(url, from, to), nil
}

// Task gives the Helm tasks of a stack template that install the app another version of it.
func Task(text, app string, c Change) (string, bool) {
	line := regexp.MustCompile(`(?m)^(\s+app: ` + regexp.QuoteMeta(app) + `\n\s+version: "?)` + regexp.QuoteMeta(c.From) + `("?)$`)
	out := line.ReplaceAllString(text, "${1}"+escape(c.To)+"${2}")
	return out, out != text
}

// Name replaces a name with its version, such as git-server-1.0.3, where neither goes on: not the 1.0.1 of 1.0.17,
// nor the git-server of my-git-server.
func Name(text, from, to string) string {
	var b strings.Builder
	for {
		i := strings.Index(text, from)
		if i < 0 {
			b.WriteString(text)
			return b.String()
		}
		after := text[i+len(from):]
		b.WriteString(text[:i])
		if (i > 0 && inName.MatchString(text[i-1:i])) || goesOn.MatchString(after) {
			b.WriteString(from)
		} else {
			b.WriteString(to)
		}
		// What is before the next place is no more in text: a name that follows at once would be part of this one.
		text = after
	}
}

var inName = regexp.MustCompile(`[A-Za-z0-9-]`)

// Notice changes the version of a chart of others in its entry of the file NOTICE, which begins with "- charts/<chart>/".
func Notice(text, chart string, c Change) string {
	entry := regexp.MustCompile(`(?m)^- .*(?:\n  .*)*`)
	at := "charts/" + chart + "/charts/"
	from := regexp.MustCompile(`(^|[^0-9A-Za-z.])(v?)` + regexp.QuoteMeta(strings.TrimPrefix(c.From, "v")) + `([^0-9A-Za-z.]|\.?$|\.?\s)`)
	return entry.ReplaceAllStringFunc(text, func(e string) string {
		if !strings.Contains(e, at) {
			return e
		}
		return from.ReplaceAllString(e, "${1}${2}"+escape(strings.TrimPrefix(c.To, "v"))+"${3}")
	})
}

// Row changes the version of an app in the template's row of the table in docs/stacks/README.md: `postgresql` (twice) 1.1.0.
func Row(text, template, app string, c Change) string {
	lines := strings.Split(text, "\n")
	cell := regexp.MustCompile("(`" + regexp.QuoteMeta(app) + "`(?: \\([^)]*\\))? )" + regexp.QuoteMeta(c.From) + `(\D|$)`)
	for i, line := range lines {
		if strings.HasPrefix(line, "| `"+template+"` |") {
			lines[i] = cell.ReplaceAllString(line, "${1}"+escape(c.To)+"${2}")
		}
	}
	return strings.Join(lines, "\n")
}
