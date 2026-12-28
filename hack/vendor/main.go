// vendor fetches the subcharts of hack/vendor/charts/<chart>.yaml, unpacked, into
// charts/<chart>/charts: vendor [chart]..., every list without an argument. It checks each
// package's digest, takes out the subcharts that drop names, with the dependencies that name them
// (turned off by values they would still be in the package, and Helm installs no chart whose
// listed dependencies are missing), and the files that remove names, trims the descriptions of the files of trim, and puts in the
// patches.
//
// To move to another version, change version, url and sha256 in the list, run this, read the
// chart's changes, and give the catalog's chart the new version, appVersion and image tags.
// "vendor -digest <url>" prints the digest of a package.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/petasus-ai/kaas-app-catalog/internal/vendored"
)

func main() {
	args := os.Args[1:]
	if len(args) >= 2 && args[0] == "-digest" {
		s := vendored.Subchart{URL: args[1]}
		if len(args) > 2 {
			s.Version = args[2]
		}
		data, err := fetch(s)
		check(err)
		fmt.Println(digest(data))
		return
	}
	lists, err := vendored.Load(".")
	check(err)
	if len(args) == 0 {
		for chart := range lists {
			args = append(args, chart)
		}
		sort.Strings(args)
	}
	for _, chart := range args {
		if lists[chart] == nil {
			check(fmt.Errorf("no %s/%s.yaml", vendored.Dir, chart))
		}
		for _, s := range lists[chart] {
			dest := filepath.Join("charts", chart, "charts", s.Is())
			check(vendor(s, dest))
			fmt.Printf("%s: %s %s\n", dest, s.Is(), s.Version)
		}
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func vendor(s vendored.Subchart, dest string) error {
	work, err := os.MkdirTemp("", "vendor")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if s.Local != "" {
		if err := os.CopyFS(filepath.Join(work, s.Local), os.DirFS(filepath.Join("charts", s.Local))); err != nil {
			return err
		}
	} else {
		data, err := fetch(s)
		if err != nil {
			return err
		}
		if got := digest(data); got != s.SHA256 {
			return fmt.Errorf("%s: the digest is %s, not %s", s.URL, got, s.SHA256)
		}
		if err := unpack(data, work); err != nil {
			return fmt.Errorf("%s: %w", s.URL, err)
		}
	}
	chart := filepath.Join(work, s.Is())
	if _, err := os.Stat(filepath.Join(chart, "Chart.yaml")); err != nil {
		return fmt.Errorf("%s holds no chart %s", s.URL, s.Is())
	}
	if err := drop(chart, s.Drop); err != nil {
		return err
	}
	for _, r := range s.Remove {
		if !filepath.IsLocal(r) {
			return fmt.Errorf("remove: %s is outside the chart", r)
		}
		if _, err := os.Lstat(filepath.Join(chart, r)); err != nil {
			return fmt.Errorf("remove: %w", err)
		}
		if err := os.RemoveAll(filepath.Join(chart, r)); err != nil {
			return err
		}
	}
	if err := trim(chart, s.Trim); err != nil {
		return err
	}
	for _, p := range s.Patches {
		file, err := filepath.Abs(filepath.Join(vendored.Dir, p))
		if err != nil {
			return err
		}
		cmd := exec.Command("git", "apply", "--whitespace=nowarn", file)
		cmd.Dir, cmd.Stderr = chart, os.Stderr
		// Outside a repository, so that git takes the paths as they are.
		cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(work))
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("the patch %s: %w", p, err)
		}
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.CopyFS(dest, os.DirFS(chart))
}

// fetch reads the package; an OCI registry's through the helm command.
func fetch(s vendored.Subchart) ([]byte, error) {
	if strings.HasPrefix(s.URL, "oci://") {
		dir, err := os.MkdirTemp("", "vendor")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		cmd := exec.Command("helm", "pull", s.URL, "--version", s.Version, "-d", dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("helm pull %s: %w: %s", s.URL, err, out)
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*.tgz"))
		if len(files) != 1 {
			return nil, fmt.Errorf("helm pull %s gave %d packages", s.URL, len(files))
		}
		return os.ReadFile(files[0])
	}
	client := http.Client{Timeout: 3 * time.Minute}
	res, err := client.Get(s.URL)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", s.URL, res.Status)
	}
	return io.ReadAll(res.Body)
}

// unpack writes the package's files under dir, and the packages in its charts/ unpacked too.
func unpack(data []byte, dir string) error {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		name := filepath.Clean(h.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("the package has the path %s", h.Name)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		file := filepath.Join(dir, name)
		if filepath.Base(filepath.Dir(name)) == "charts" && strings.HasSuffix(name, ".tgz") {
			if err := unpack(body, filepath.Dir(file)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, body, 0o644); err != nil {
			return err
		}
	}
}

// trim takes the descriptions out of the files the globs name.
func trim(chart string, globs []string) error {
	for _, g := range globs {
		if !filepath.IsLocal(g) {
			return fmt.Errorf("trim: %s is outside the chart", g)
		}
		files, err := filepath.Glob(filepath.Join(chart, g))
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("trim: the chart has no %s", g)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			if err := os.WriteFile(file, []byte(vendored.TrimDescriptions(string(data))), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// drop takes the subcharts out of charts/ and their entries out of Chart.yaml's dependencies,
// whose other text stays.
func drop(chart string, names []string) error {
	if err := os.RemoveAll(filepath.Join(chart, "Chart.lock")); err != nil {
		return err
	}
	if len(names) == 0 {
		return nil
	}
	gone := map[string]bool{}
	for _, n := range names {
		gone[n] = true
		if err := os.RemoveAll(filepath.Join(chart, "charts", n)); err != nil {
			return err
		}
	}
	file := filepath.Join(chart, "Chart.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	top := doc.Content[0]
	dropped := 0
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value != "dependencies" {
			continue
		}
		deps := top.Content[i+1]
		var keep []*yaml.Node
		for _, d := range deps.Content {
			var entry struct{ Name, Alias string }
			if err := d.Decode(&entry); err != nil {
				return err
			}
			if gone[entry.Name] || (entry.Alias != "" && gone[entry.Alias]) {
				dropped++
				continue
			}
			keep = append(keep, d)
		}
		// The lines of the list, from the key to the next top-level one, are written again.
		lines := strings.SplitAfter(string(data), "\n")
		start, end := top.Content[i].Line-1, len(lines)
		for l := start + 1; l < len(lines); l++ {
			if s := lines[l]; strings.TrimSpace(s) != "" && !strings.ContainsAny(s[:1], " -#") {
				end = l
				break
			}
		}
		text := ""
		if len(keep) > 0 {
			deps.Content = keep
			b, err := yaml.Marshal(map[string]*yaml.Node{"dependencies": deps})
			if err != nil {
				return err
			}
			text = string(b)
		}
		data = []byte(strings.Join(lines[:start], "") + text + strings.Join(lines[end:], ""))
		break
	}
	if dropped == 0 {
		return fmt.Errorf("%s has none of %s to drop", file, strings.Join(names, ", "))
	}
	left, _ := os.ReadDir(filepath.Join(chart, "charts"))
	if len(left) == 0 {
		if err := os.RemoveAll(filepath.Join(chart, "charts")); err != nil {
			return err
		}
	}
	return os.WriteFile(file, data, 0o644)
}
