package catalog

import (
	"fmt"
	"sort"
	"strings"

	"helm.sh/helm/v3/pkg/chart"

	"github.com/petasus-ai/kaas-app-catalog/internal/constants"
	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-app-catalog/internal/requires"
)

// AppsDoc is docs/apps.md: every chart of the catalog by category, with its level, versions,
// what it needs and the licenses of what it installs. What it is comes from texts.
func (c *Catalog) AppsDoc(texts descriptions.Texts) (string, error) {
	byCategory := map[string][]*chart.Chart{}
	for _, ch := range c.Charts {
		cat := c.Config.Category(ch)
		if cat == "" {
			return "", fmt.Errorf("the chart %s has no category in import-config.yaml", ch.Name())
		}
		byCategory[cat] = append(byCategory[cat], ch)
	}
	categories := make([]string, 0, len(byCategory))
	for cat := range byCategory {
		categories = append(categories, cat)
	}
	sort.Strings(categories)
	var b strings.Builder
	b.WriteString("# Helm apps\n\nThe Helm charts of the App Catalog, by their category in the App Store. " +
		"Made by `make apps`\nfrom `charts/` and `catalog/`; do not edit it.\n\n" +
		"**App version** is the version of the software. **License** covers what the chart installs; the\n" +
		"charts of our own are Apache-2.0. The stack templates have [guides](README.md).\n\n" +
		"An operator is for the whole cluster, so installing one needs the `cluster-admin` role. An app that\n" +
		"uses an operator needs the operator there first, and the `admin` role in its project.\n")
	for _, cat := range categories {
		fmt.Fprintf(&b, "\n## %s\n\n| App | What it is | Level | Chart | App version | License |\n|---|---|---|---|---|---|\n", cat)
		list := byCategory[cat]
		sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
		for _, ch := range list {
			md := ch.Metadata
			license := md.Annotations[constants.LicenseAnnotationKey]
			if license == "" {
				return "", fmt.Errorf("the chart %s has no annotation %s", ch.Name(), constants.LicenseAnnotationKey)
			}
			what := firstSentence(texts.English(ch))
			if requires.Parse(md.Annotations[requires.Annotation]).Has(requires.GPU) {
				what += " Needs a GPU."
			}
			fmt.Fprintf(&b, "| `%s` | %s | `%s` | %s | %s | %s |\n", ch.Name(), cell(what), c.Levels.Charts[ch.Name()],
				md.Version, md.AppVersion, cell(license))
		}
	}
	return b.String(), nil
}

// firstSentence is the text up to the first period that ends a sentence.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i+1]
	}
	return s
}

func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }
