package catalog

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"

	"github.com/petasus-ai/kaas-app-catalog/internal/constants"
	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
)

// gb2312 is the part of GBK that is GB2312, the characters of mainland China: GBK has the
// Traditional ones too, but with a byte below 0xA1.
func gb2312(s string) bool {
	b, err := simplifiedchinese.GBK.NewEncoder().String(s)
	return err == nil && len(b) == 2 && b[0] >= 0xA1 && b[1] >= 0xA1
}

func encodes(e encoding.Encoding) func(string) bool {
	return func(s string) bool {
		_, err := e.NewEncoder().String(s)
		return err == nil
	}
}

// eachText gives check every text of the apps, the stack templates and the models that users read, by
// language, with the English.
func eachText(t *testing.T, check func(what string, texts map[string]string)) {
	t.Helper()
	with := func(english string, others map[string]string) map[string]string {
		all := maps.Clone(others)
		if all == nil {
			all = map[string]string{}
		}
		all[descriptions.English] = english
		return all
	}
	c := load(t)
	texts, err := descriptions.Load(filepath.Join(root, "catalog", "descriptions"))
	if err != nil {
		t.Fatal(err)
	}
	for name, ch := range c.Charts {
		check("the app "+name, with(texts.English(ch), texts.Of(ch)))
		check("the summary of the app "+name, texts.Summaries(ch))
	}
	for _, tpl := range c.Templates {
		data, err := json.Marshal(tpl.Object.Object["spec"])
		if err != nil {
			t.Fatal(err)
		}
		spec := struct {
			Description  string            `json:"description"`
			Descriptions map[string]string `json:"descriptions"`
			Parameters   []struct {
				Name        string            `json:"name"`
				Label       map[string]string `json:"label"`
				Description map[string]string `json:"description"`
				Effect      map[string]string `json:"effect"`
			} `json:"parameters"`
			Outputs []struct {
				Name         string            `json:"name"`
				Description  string            `json:"description"`
				Descriptions map[string]string `json:"descriptions"`
			} `json:"outputs"`
			Backup []struct {
				Name     string `json:"name"`
				Contents []struct {
					Title       map[string]string `json:"title"`
					Description map[string]string `json:"description"`
				} `json:"contents"`
			} `json:"backup"`
		}{}
		if err := json.Unmarshal(data, &spec); err != nil {
			t.Fatal(err)
		}
		check("the template "+tpl.Name(), with(spec.Description, spec.Descriptions))
		summaries := map[string]string{}
		if err := json.Unmarshal([]byte(tpl.Object.GetAnnotations()[constants.SummariesAnnotationKey]), &summaries); err != nil {
			t.Fatalf("the summaries of %s: %v", tpl.Name(), err)
		}
		check("the summary of the template "+tpl.Name(), summaries)
		for _, p := range spec.Parameters {
			check(tpl.Name()+", the label of "+p.Name, p.Label)
			check(tpl.Name()+", the description of "+p.Name, p.Description)
			// Only a parameter whose effect was seen in the chart says one.
			if p.Effect != nil {
				check(tpl.Name()+", the effect of "+p.Name, p.Effect)
			}
		}
		for _, o := range spec.Outputs {
			check(tpl.Name()+", the output "+o.Name, with(o.Description, o.Descriptions))
		}
		for _, b := range spec.Backup {
			for _, c := range b.Contents {
				check(tpl.Name()+", the backup of "+b.Name, c.Title)
				check(tpl.Name()+", the backup of "+b.Name, c.Description)
			}
		}
	}
}

// Every text that users read is in the console's five languages (CLAUDE.md).
func TestEveryTextIsInEachLanguage(t *testing.T) {
	t.Parallel()
	read := 0
	eachText(t, func(what string, texts map[string]string) {
		read++
		for _, language := range append([]string{descriptions.English}, descriptions.Languages...) {
			if strings.TrimSpace(texts[language]) == "" {
				t.Errorf("%s is not in %s", what, language)
			}
		}
		if len(texts) != len(descriptions.Languages)+1 {
			t.Errorf("%s has %d languages, not the console's: %v", what, len(texts), slices.Sorted(maps.Keys(texts)))
		}
	})
	if read < 800 {
		t.Errorf("only %d texts were read", read)
	}
}

// never is the glossary's table of that name: by language, each form that no text may have, and what
// to write.
func never(t *testing.T) map[string]map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "docs", "localization", "glossary.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, found := strings.Cut(string(data), "\n## Never\n")
	if !found {
		t.Fatal("docs/localization/glossary.md has no part Never")
	}
	table, _, _ = strings.Cut(table, "\n## ")
	out := map[string]map[string]string{}
	for _, line := range strings.Split(table, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 5 || strings.TrimSpace(cells[1]) == "Language" || strings.HasPrefix(strings.TrimSpace(cells[1]), "-") {
			continue
		}
		language, form := strings.Trim(cells[1], " `"), strings.Trim(cells[2], " `")
		if form == "" || (language != descriptions.English && !slices.Contains(descriptions.Languages, language)) {
			t.Fatalf("docs/localization/glossary.md: the row %q is not | language | form | use instead |", line)
		}
		if out[language] == nil {
			out[language] = map[string]string{}
		}
		out[language][form] = strings.TrimSpace(cells[3])
	}
	return out
}

func TestNoTextHasAFormTheGlossaryRulesOut(t *testing.T) {
	t.Parallel()
	forms := never(t)
	for _, language := range append([]string{descriptions.English}, descriptions.Languages...) {
		if len(forms[language]) == 0 {
			t.Errorf("the glossary rules out nothing in %s: is its table read?", language)
		}
	}
	eachText(t, func(what string, texts map[string]string) {
		for language, text := range texts {
			for form, instead := range forms[language] {
				if strings.Contains(text, form) {
					t.Errorf("%s: %s has %q; the glossary has %s", what, language, form, instead)
				}
			}
		}
	})
}

// The texts that people read in Chinese and Japanese have the characters of their own language,
// and no space where YAML folded a line between two of them. The parentheses are those of the
// console's glossaries: half-width in Japanese, full-width in Chinese.
func TestChineseAndJapaneseAreWrittenAsTheConsoleWritesThem(t *testing.T) {
	t.Parallel()
	const cjk = `[\x{3000}-\x{303f}\p{Hiragana}\p{Katakana}\p{Han}\x{ff00}-\x{ffef}]`
	folded := regexp.MustCompile(cjk + ` ` + cjk)
	han := regexp.MustCompile(`\p{Han}`)
	writes := map[string]func(string) bool{
		"zh": gb2312,
		"tc": encodes(traditionalchinese.Big5),
		"ja": encodes(japanese.ShiftJIS),
	}
	parentheses := map[string]*regexp.Regexp{
		"zh": regexp.MustCompile(` \(`),
		"tc": regexp.MustCompile(` \(`),
		"ja": regexp.MustCompile(`[（）]`),
	}
	read := 0
	check := func(what string, texts map[string]string) {
		for language, writes := range writes {
			text := texts[language]
			if text == "" {
				continue
			}
			read++
			if at := folded.FindString(text); at != "" {
				t.Errorf("%s: %s has a space between two characters, %q: write the text on one line", what, language, at)
			}
			for _, char := range han.FindAllString(text, -1) {
				if !writes(char) {
					t.Errorf("%s: %s has %s, which that language does not write", what, language, char)
				}
			}
			// The one exception of the Traditional Chinese glossary.
			if parentheses[language].MatchString(strings.ReplaceAll(text, "自訂資源定義 (CRD)", "")) {
				t.Errorf("%s: %s has the parentheses of another language: %s", what, language, text)
			}
		}
	}

	eachText(t, check)
	if read < 1000 {
		t.Errorf("only %d texts were read", read)
	}
}

// The page of a stack's backups tells the size of each content by its tables or resources. One of an item may name
// none: it has the rest.
func TestTheContentsOfABackupCanBeMeasured(t *testing.T) {
	t.Parallel()
	named := 0
	for _, tpl := range load(t).Templates {
		data, err := json.Marshal(tpl.Object.Object["spec"])
		if err != nil {
			t.Fatal(err)
		}
		spec := struct {
			Backup []struct {
				Name     string `json:"name"`
				Contents []struct {
					Tables []string `json:"tables"`
					Kinds  []string `json:"kinds"`
				} `json:"contents"`
			} `json:"backup"`
		}{}
		if err := json.Unmarshal(data, &spec); err != nil {
			t.Fatal(err)
		}
		for _, b := range spec.Backup {
			rest := 0
			for _, c := range b.Contents {
				if len(c.Tables)+len(c.Kinds) == 0 {
					rest++
				} else if named++; (b.Name == "resources") != (len(c.Kinds) > 0) || len(c.Tables) > 0 && len(c.Kinds) > 0 {
					t.Errorf("%s: %s names tables or kinds that are not its own", tpl.Name(), b.Name)
				}
			}
			if len(b.Contents) > 1 && rest > 1 {
				t.Errorf("%s: %d contents of %s have no size: name their tables or kinds", tpl.Name(), rest, b.Name)
			}
		}
	}
	if named == 0 {
		t.Error("no content names a table or a kind")
	}
}
