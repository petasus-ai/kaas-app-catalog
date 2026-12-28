package dockerhub

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Quay is quay.io's API. The first push of an image makes its repository, a private one, and the
// registry's login cannot change that: it takes an OAuth token with the scope repo:admin.
type Quay struct {
	// API is its address, https://quay.io/api/v1.
	API   string
	Token string
}

// Open makes the repository of a copy public. It changes no repository but those of Home.
func (q Quay) Open(ctx context.Context, image string) error {
	name, ok := strings.CutPrefix(image, Home)
	repository, _, tagged := strings.Cut(name, ":")
	if !ok || !tagged || repository == "" {
		return fmt.Errorf("%s is not a copy of the catalog's", image)
	}
	path := strings.TrimPrefix(Home, "quay.io/") + repository
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, q.API+"/repository/"+path+"/changevisibility",
		strings.NewReader(`{"visibility": "public"}`))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+q.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("make %s public: %s: %s", path, resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}
