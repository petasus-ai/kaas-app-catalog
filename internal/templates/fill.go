package templates

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Values are the placeholders' values in a cluster. An empty route value has no value there.
type Values struct {
	// ImageRegistry is ${IMAGE_REGISTRY}, for an image a manifest task names: the prefix the
	// site mirrors the catalog's images under, the add-on's value imageRegistry. Empty is a
	// value: the images come from their own registries.
	ImageRegistry string
	// RouteDomain is ${ROUTE_DOMAIN}: the shared Gateway's first project domain.
	RouteDomain string
	// RouteScheme is ${ROUTE_SCHEME}: https when the shared Gateway serves HTTPS, http when it
	// does not or there is none.
	RouteScheme string
}

// placeholder matches the placeholders, and only them: a manifest may hold a shell script
// with ${HOME}, which stays as it is.
var placeholder = regexp.MustCompile(`\$\{(IMAGE_REGISTRY|ROUTE_DOMAIN|ROUTE_SCHEME)\}`)

// lookup is the placeholder's value, and whether it has one in the cluster.
func (v Values) lookup(name string) (string, bool) {
	switch name {
	case "IMAGE_REGISTRY":
		return v.ImageRegistry, true
	case "ROUTE_DOMAIN":
		return v.RouteDomain, v.RouteDomain != ""
	case "ROUTE_SCHEME":
		return v.RouteScheme, v.RouteScheme != ""
	}
	return "", false
}

// Fill returns a copy of the template with its placeholders filled. A parameter's default
// with a placeholder that has no value is left out, so the user fills the parameter in, and so
// is such a value of its enum, with the enum when none is left: an enum of the default alone
// locks the parameter where the cluster gives its value, and only there. A placeholder without
// a value anywhere else is an error, and the template is not made.
func Fill(in *unstructured.Unstructured, v Values) (*unstructured.Unstructured, error) {
	out := in.DeepCopy()
	params, _, _ := unstructured.NestedSlice(out.Object, "spec", "parameters")
	for _, p := range params {
		m, ok := p.(map[string]interface{})
		if !ok {
			continue
		}
		if def, ok := m["default"].(string); ok && len(unfilled(def, v)) > 0 {
			delete(m, "default")
		}
		if enum, ok := m["enum"].([]interface{}); ok {
			var kept []interface{}
			for _, item := range enum {
				if s, ok := item.(string); !ok || len(unfilled(s, v)) == 0 {
					kept = append(kept, item)
				}
			}
			if len(kept) > 0 {
				m["enum"] = kept
			} else {
				delete(m, "enum")
			}
		}
	}
	if params != nil {
		if err := unstructured.SetNestedSlice(out.Object, params, "spec", "parameters"); err != nil {
			return nil, err
		}
	}

	var missing []string
	filled := walk(out.Object, func(s string) string {
		missing = append(missing, unfilled(s, v)...)
		return placeholder.ReplaceAllStringFunc(s, func(m string) string {
			val, _ := v.lookup(m[2 : len(m)-1])
			return val
		})
	})
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s has no value in this cluster", strings.Join(unique(missing), ", "))
	}
	out.Object = filled.(map[string]interface{})
	return out, nil
}

// unfilled lists the placeholders of s that have no value.
func unfilled(s string, v Values) []string {
	var out []string
	for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
		if _, ok := v.lookup(m[1]); !ok {
			out = append(out, m[0])
		}
	}
	return out
}

// walk returns node with f applied to every string in it, map keys aside.
func walk(node interface{}, f func(string) string) interface{} {
	switch n := node.(type) {
	case string:
		return f(n)
	case map[string]interface{}:
		for k, val := range n {
			n[k] = walk(val, f)
		}
		return n
	case []interface{}:
		for i := range n {
			n[i] = walk(n[i], f)
		}
		return n
	}
	return node
}

func unique(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
