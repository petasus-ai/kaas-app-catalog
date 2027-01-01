package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"
)

// What a try cannot see keeps a pull request from merging itself: a chart that was not tried, and a license that
// changed. person gives the reasons for a person to look, none where there are none.
func person(tries []Case, without, charts []string, old string) []string {
	var why []string
	for _, chart := range without {
		why = append(why, chart+" was not tried")
	}
	for _, chart := range charts {
		if slices.Contains(without, chart) {
			continue
		}
		if slices.ContainsFunc(tries, func(c Case) bool { return c.App == chart && c.License != "" }) {
			continue
		}
		if reason := license(chart, old); reason != "" {
			why = append(why, chart+": "+reason)
		}
	}
	return why
}

// license compares the license files of an app's source at the two versions, and says what is wrong.
func license(app, old string) string {
	from, to := chartOf(old, app).AppVersion, chartOf(".", app).AppVersion
	if from == to {
		return ""
	}
	text, err := os.ReadFile(filepath.Join("charts", app, "Chart.yaml"))
	if err != nil {
		return err.Error()
	}
	var chart struct {
		Sources []string `json:"sources"`
	}
	if err := yaml.Unmarshal(text, &chart); err != nil {
		return err.Error()
	}
	compared := false
	for _, source := range chart.Sources {
		repo, ok := strings.CutPrefix(source, "https://github.com/")
		if !ok || strings.HasPrefix(repo, "petasus-ai/") {
			continue
		}
		before, after := licenseFiles(repo, from), licenseFiles(repo, to)
		if len(before) == 0 || len(after) == 0 {
			continue
		}
		compared = true
		if !maps.Equal(before, after) {
			return fmt.Sprintf("the license files of %s differ between %s and %s", repo, from, to)
		}
	}
	if !compared {
		return "its license could not be compared"
	}
	return ""
}

var isLicense = regexp.MustCompile(`(?i)^(licen[sc]e|copying)`)

// licenseFiles gives the content hash of each license file at the top of a repository at a version, or nothing.
func licenseFiles(repo, version string) map[string]string {
	version = strings.TrimPrefix(version, "v")
	for _, tag := range []string{"v" + version, version} {
		out, err := exec.Command("gh", "api", "repos/"+repo+"/contents?ref="+tag).Output()
		if err != nil {
			continue
		}
		return parseLicenses(out)
	}
	return nil
}

func parseLicenses(listing []byte) map[string]string {
	var files []struct{ Name, Sha string }
	if json.Unmarshal(listing, &files) != nil {
		return nil
	}
	found := map[string]string{}
	for _, f := range files {
		if isLicense.MatchString(f.Name) {
			found[f.Name] = f.Sha
		}
	}
	return found
}

// verdict hands the workflow what its status says: success, and Renovate may merge, or pending, and a person does.
func verdict(why []string) error {
	state, text := "success", "Tried on a cluster, with the same license"
	if len(why) > 0 {
		state, text = "pending", "A person merges: "+strings.Join(why, "; ")
		summary("\nA person merges this: %s.", strings.Join(why, "; "))
	}
	if r := []rune(text); len(r) > 140 { // what GitHub takes
		text = string(r[:137]) + "..."
	}
	fmt.Println(state+":", text)
	file := os.Getenv("GITHUB_OUTPUT")
	if file == "" {
		return nil
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "state=%s\ntext=%s\n", state, text)
	return err
}
