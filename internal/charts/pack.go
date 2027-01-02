package charts

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"reflect"
	"sort"
	"time"

	"helm.sh/helm/v3/pkg/chart"
	"sigs.k8s.io/yaml"
)

// Pack is the chart as a package whose files all have the time at. Helm writes the time at which it packages into them, so its
// packages of one chart differ.
func Pack(c *chart.Chart, at time.Time) ([]byte, error) {
	dir, err := os.MkdirTemp("", "pack")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file, err := Package(c, dir)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	in, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	zipper := gzip.NewWriter(&out)
	// What Helm puts there.
	zipper.Extra, zipper.Comment = in.Extra, in.Comment
	tape := tar.NewWriter(zipper)
	for from := tar.NewReader(in); ; {
		h, err := from.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if err := tape.WriteHeader(&tar.Header{Name: h.Name, Mode: h.Mode, Size: h.Size, ModTime: at.UTC().Truncate(time.Second)}); err != nil {
			return nil, err
		}
		if _, err := io.Copy(tape, from); err != nil {
			return nil, err
		}
	}
	if err := tape.Close(); err != nil {
		return nil, err
	}
	if err := zipper.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Differ lists the files in which two packages differ, sorted. The times of the files do not count, nor how a Chart.yaml is
// written, as another Helm may write it otherwise.
func Differ(a, b []byte) ([]string, error) {
	was, err := contents(a)
	if err != nil {
		return nil, err
	}
	is, err := contents(b)
	if err != nil {
		return nil, err
	}
	var out []string
	for name, data := range was {
		if other, ok := is[name]; !ok || !sameFile(name, data, other) {
			out = append(out, name)
		}
	}
	for name := range is {
		if _, ok := was[name]; !ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

func sameFile(name string, a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	if base := path.Base(name); base != "Chart.yaml" && base != "Chart.lock" {
		return false
	}
	var x, y interface{}
	return yaml.Unmarshal(a, &x) == nil && yaml.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// contents are the files of a package.
func contents(data []byte) (map[string][]byte, error) {
	zipped, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for tape := tar.NewReader(zipped); ; {
		h, err := tape.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if _, ok := out[h.Name]; ok {
			return nil, fmt.Errorf("the package has %s twice", h.Name)
		}
		if out[h.Name], err = io.ReadAll(tape); err != nil {
			return nil, err
		}
	}
}
