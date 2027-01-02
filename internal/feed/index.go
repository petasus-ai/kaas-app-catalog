package feed

import (
	"fmt"
	"slices"
	"time"

	"github.com/Masterminds/semver/v3"
	"helm.sh/helm/v3/pkg/chart"
	"sigs.k8s.io/yaml"
)

// Index is the index.yaml of a Helm repository. Helm's own package for it brings along what talks to registries and
// databases, which the program in the clusters does without.
type Index struct {
	APIVersion string    `json:"apiVersion"`
	Generated  time.Time `json:"generated"`
	// Entries has the versions of each chart, the newest first.
	Entries map[string][]*ChartVersion `json:"entries"`
}

// ChartVersion is a version of a chart in an index.
type ChartVersion struct {
	*chart.Metadata
	URLs    []string  `json:"urls"`
	Created time.Time `json:"created"`
	// Digest is the SHA-256 of the package.
	Digest string `json:"digest"`
}

// NewIndex is an index without charts.
func NewIndex() *Index { return &Index{APIVersion: "v1", Entries: map[string][]*ChartVersion{}} }

// ReadIndex reads an index.yaml, and refuses one with a version that could not be got or compared.
func ReadIndex(data []byte) (*Index, error) {
	index := NewIndex()
	if err := yaml.Unmarshal(data, index); err != nil {
		return nil, err
	}
	for name, versions := range index.Entries {
		for _, v := range versions {
			if v == nil || v.Metadata == nil || v.Name != name || len(v.URLs) == 0 || v.Digest == "" {
				return nil, fmt.Errorf("a version of %s has another name, no address or no digest", name)
			}
			if _, err := semver.NewVersion(v.Version); err != nil {
				return nil, fmt.Errorf("the version %q of %s: %w", v.Version, name, err)
			}
		}
	}
	return index, nil
}

// Write writes the index.yaml.
func (i *Index) Write() ([]byte, error) {
	for _, versions := range i.Entries {
		slices.SortStableFunc(versions, func(a, b *ChartVersion) int { return number(b).Compare(number(a)) })
	}
	return yaml.Marshal(i)
}

func number(v *ChartVersion) *semver.Version {
	n, err := semver.NewVersion(v.Version)
	if err != nil {
		return &semver.Version{}
	}
	return n
}

// Get is the version of the chart, or nil.
func (i *Index) Get(name, version string) *ChartVersion {
	for _, v := range i.Entries[name] {
		if v.Version == version {
			return v
		}
	}
	return nil
}
