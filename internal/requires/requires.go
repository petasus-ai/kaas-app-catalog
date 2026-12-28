// Package requires reads what a chart or a stack template of the catalog needs from the
// cluster before the catalog puts it in: the annotation catalog.petasus.io/requires, a
// comma-separated list, on the chart (Chart.yaml) or the template (metadata.annotations). A chart
// may require only gpu.
package requires

import (
	"sort"
	"strings"
)

// Annotation lists what a chart or a template needs.
const Annotation = "catalog.petasus.io/requires"

const (
	// GPU is the chart value gpu.enabled, which the site switch KAAS_CATALOG_GPU_ENABLED
	// sets: the GPU examples and their large images.
	GPU = "gpu"
	// SharedGateway is the cluster's shared Gateway kubelb/kubelb, which only a cluster
	// bound to a Service Hub has. A route anywhere else is refused, so a template with one is
	// made only once the Gateway is there.
	SharedGateway = "shared-gateway"
	// CRDPrefix goes before the name of a CustomResourceDefinition the cluster must have, such
	// as crd:kafkas.kafka.strimzi.io: a template that makes the resources of an operator is made
	// once the operator is there, so that no template installs an operator another one has.
	CRDPrefix = "crd:"
)

// CRDs lists, in order, the CustomResourceDefinitions the set names.
func (s Set) CRDs() []string {
	var out []string
	for r := range s {
		if name, ok := strings.CutPrefix(r, CRDPrefix); ok && name != "" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Set is a set of requirements, or of what a cluster has.
type Set map[string]bool

// Parse reads the annotation's value.
func Parse(value string) Set {
	s := Set{}
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			s[item] = true
		}
	}
	return s
}

// Missing lists, in order, the requirements that have is without.
func (s Set) Missing(have Set) []string {
	var missing []string
	for r := range s {
		if !have[r] {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	return missing
}

// Has says whether the set holds r.
func (s Set) Has(r string) bool { return s[r] }
