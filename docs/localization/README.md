# The languages of the catalog

This is for anyone who writes or changes a text that users of the App Store read, person or AI: the descriptions of apps, stack templates, models
and outputs, and the labels and descriptions of parameters. [CLAUDE.md](../../CLAUDE.md#every-text-users-read-is-in-all-five-languages) says which
files have them and what to do when one changes.

| Code | Language |
|---|---|
| `en` | English (American), the source of every other language |
| `ko` | Korean |
| `zh` | Simplified Chinese, as in mainland China |
| `tc` | Traditional Chinese, as in Taiwan |
| `ja` | Japanese |

## Which glossary decides

1. **The console's**, `docs/localization/glossary-ko.md`, `glossary-zh.md`, `glossary-tc.md` and `glossary-ja.md` in the repository ks-console. The App Store is a
   part of the console, so a text here has the console's words for a project, a Secret, a route or a volume, and its rules of style.
2. **[The catalog's](glossary.md)**, for what the console's do not have: terms of the apps, the sentences that come back in many descriptions, and the
   few places where an app's own word is right and the console's is not. It does not repeat the console's terms, as two copies drift apart.

Without access to ks-console, take the words of the texts that are here: they follow its glossaries. Say so in the pull request.

## Style

| | en | ko | zh | tc | ja |
|---|---|---|---|---|---|
| Sentences | Full sentences, one idea each | 합니다, and 하세요 for what to do | No needless 您 or 它 | No needless 您 or 它 | です/ます |
| Labels | Short noun phrase, sentence case | Short noun phrase | The same | The same | The same |
| Parentheses | `name (note)` | `이름(설명)` | `名称（说明）` | `名稱（說明）`, but 自訂資源定義 (CRD) | `名前(説明)` |
| Beside Latin letters and digits | | 조사 joins: `GPU는` | A space: `GPU 节点` | A space: `GPU 節點` | No space: `GPUノード` |

- **The first sentence says what it is.**
- **An app and a stack template have a summary too**, one line of at most 160 characters: what it does, for a reader who chooses. The card and the head of
  the page show it, and the page has the description below. So the summary is no copy of the first sentence.
- **A description has one paragraph or two**, with an empty line between them: what it is and runs, then its data, the connection to it and how to go on.
  Every language has as many as the English. Write it as a block (`|-`), each paragraph on one line: YAML makes a space of a line break, which Chinese and
  Japanese do not have. English may be folded (`>-`, with two empty lines between paragraphs). Every other text is one line.
- **Literals stay as they are**: names of products, objects and keys, commands, values the user types, `<release>-admin`, ports, versions.
- **At most 1,024 characters** for a description.
- **Say what "it" is.** Each language names the thing where the reader could take another one for it.
- **An example may fit the reader**: a time in Seoul is one in Tokyo, Beijing or Taipei in that language, with the hour of that place.
- **A model's descriptions** are short noun phrases for its card. They say what the model is for, and need not repeat the English. They are the summary of its app. The app's
  description is that line and the sentences of [A model app](glossary.md#a-model-app), which `internal/descriptions/model.go` adds.

## Adding a term

Add a row to [Terms](glossary.md#terms) when neither glossary has the term in that sense, before you use it:

- **English:** the term, with its sense in parentheses when the word has others.
- **Each language:** the form that vendors publish in that region: for `ko`, the Kubernetes Korean glossary and the Korean pages of vendors; for `zh`,
  kubernetes.io/zh-cn and NVIDIA's pages; for `tc`, Microsoft Learn and Google Cloud in zh-TW, never the form of `zh`; for `ja`, kubernetes.io/ja and the vendors'
  Japanese pages. The product's own pages in that language come first for its own terms.
- **Note:** the page you found it on, or `Composed` where there is none, and why it is not the console's term where the two differ.

A term that other screens of the console need too belongs in the console's glossary instead.

A form that must never come back goes in [Never](glossary.md#never), which a test reads (`test/catalog/languages_test.go`). It must be wrong in every text: a form that is
only sometimes wrong goes in the note of its term.
