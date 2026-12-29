package dockerhub

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenMakesACopysRepositoryPublic(t *testing.T) {
	var got []string
	status := http.StatusCreated
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		w.WriteHeader(status)
	}))
	defer srv.Close()
	q := Quay{API: srv.URL + "/api/v1", Token: "t"}

	if err := q.Open(context.Background(), Home+"library/nginx:1"); err != nil {
		t.Fatal(err)
	}
	want := `POST /api/v1/repository/petasus-ai/catalog/library/nginx/changevisibility Bearer t {"visibility": "public"}`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if err := q.Open(context.Background(), "quay.io/petasus-ai/litellm:v1"); err != nil {
		t.Fatal(err)
	}
	if want := "POST /api/v1/repository/petasus-ai/litellm/changevisibility "; len(got) != 2 || !strings.HasPrefix(got[1], want) {
		t.Fatalf("got %q, want %q", got[1:], want)
	}
	for _, other := range []string{"quay.io/edgestack/postgres:18", "docker.io/library/nginx:1", Home + "x"} {
		if err := q.Open(context.Background(), other); err == nil {
			t.Errorf("%s: no error", other)
		}
	}
	if len(got) != 2 {
		t.Errorf("a repository of others was asked for: %q", got[2:])
	}
	status = http.StatusForbidden
	if err := q.Open(context.Background(), Home+"library/nginx:1"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("a refusal gives %v", err)
	}
}
