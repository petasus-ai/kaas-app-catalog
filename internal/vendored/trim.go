package vendored

import (
	"regexp"
	"strings"
)

// description is a description with a text; a property of that name has none on its line.
var description = regexp.MustCompile(`^( *)description: +\S`)

// TrimDescriptions takes the descriptions out of the text of CustomResourceDefinitions, line by
// line, as it may hold Helm's braces, which no YAML parser reads. A description that is all there
// is of a schema stays, empty, or the schema would be null.
func TrimDescriptions(text string) string {
	lines := strings.SplitAfter(text, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		m := description.FindStringSubmatch(lines[i])
		if m == nil {
			out = append(out, lines[i])
			continue
		}
		depth := len(m[1])
		// The text goes on in the lines that are deeper, and the blank ones between them.
		next := i + 1
		for j := next; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "" {
				continue
			}
			if indent(lines[j]) <= depth {
				break
			}
			next = j + 1
		}
		first := len(out) > 0 && indent(out[len(out)-1]) < depth && strings.HasSuffix(strings.TrimSpace(out[len(out)-1]), ":")
		last := next >= len(lines) || strings.TrimSpace(lines[next]) == "" || indent(lines[next]) < depth
		if first && last {
			out = append(out, m[1]+"description: \"\"\n")
		}
		i = next - 1
	}
	return strings.Join(out, "")
}

func indent(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }
