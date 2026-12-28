package vendored

import "testing"

func TestTrimDescriptions(t *testing.T) {
	in := `{{- if .Values.crds.install }}
spec:
  versions:
  - schema:
      openAPIV3Schema:
        description: A thing.
        properties:
          description:
            description: |-
              Its text.

              More of it: with a colon.
            type: string
          any:
            description: Nothing but
              a text.
          name:
            type: string
            description: "Its name."
          list:
            items:
              type: string
        type: object
{{- end }}
`
	want := `{{- if .Values.crds.install }}
spec:
  versions:
  - schema:
      openAPIV3Schema:
        properties:
          description:
            type: string
          any:
            description: ""
          name:
            type: string
          list:
            items:
              type: string
        type: object
{{- end }}
`
	got := TrimDescriptions(in)
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if again := TrimDescriptions(got); again != want {
		t.Fatalf("a second time gave\n%s", again)
	}
}
