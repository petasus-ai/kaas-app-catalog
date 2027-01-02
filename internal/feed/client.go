package feed

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxFile is the most that is read of a file. The largest, the index, has less than 1 MB for the first 169 charts.
const maxFile = 64 << 20

// ErrUnreachable says that the server did not give the file: the network, a proxy or the server itself. It says nothing of the file.
var ErrUnreachable = errors.New("the address cannot be reached")

// ErrNotThere says that there is no file at the address.
var ErrNotThere = errors.New("not found")

// ErrRefused is an ErrUnreachable of a server that answers, but does not give the file: S3 says so of a file that it does not
// have. The publisher must not take it for ErrNotThere, or it would publish as if for the first time.
var ErrRefused = errors.New("the server refuses it")

// Client reads the published catalog.
type Client struct {
	// HTTP is what it asks with; its redirects are followed to HTTPS alone.
	HTTP *http.Client
	// Keys are those whose signature it takes.
	Keys []ed25519.PublicKey
	// Wait is how long it waits before it asks again after a failure of the server or the network, and twice that the next time.
	Wait time.Duration

	base *url.URL
}

// NewClient reads the catalog published at the address, such as https://petasus-ai.github.io/kaas-catalog.
func NewClient(address string, keys []ed25519.PublicKey) (*Client, error) {
	base, err := url.Parse(strings.TrimRight(address, "/") + "/")
	if err != nil {
		return nil, err
	}
	if err := secure(base); err != nil {
		return nil, err
	}
	return &Client{
		HTTP: &http.Client{
			Timeout: 2 * time.Minute,
			// GitHub sends the old address to a domain that Pages gets later.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("too many redirects")
				}
				return secure(req.URL)
			},
		},
		Keys: keys,
		Wait: 2 * time.Second,
		base: base,
	}, nil
}

// secure refuses an address without TLS, but for this machine's own, which a test has.
func secure(u *url.URL) error {
	if u.Scheme == "https" && u.Host != "" {
		return nil
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "http" && ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("%s is not an https address", u)
}

// List reads the list. ErrNotThere says that nothing is published at the address.
func (c *Client) List(ctx context.Context) (*List, error) {
	data, err := c.get(ctx, ListPath)
	if err != nil {
		return nil, err
	}
	return Read(data, c.Keys)
}

// File reads a file that the list names.
func (c *Client) File(ctx context.Context, f File) ([]byte, error) {
	list, err := c.base.Parse(ListPath)
	if err != nil {
		return nil, err
	}
	at, err := list.Parse(f.Path)
	if err != nil {
		return nil, err
	}
	return c.checked(ctx, at, f.SHA256)
}

// Index reads the index of the Helm repository.
func (c *Client) Index(ctx context.Context, l *List) (*Index, error) {
	data, err := c.File(ctx, l.Index)
	if err != nil {
		return nil, err
	}
	index, err := ReadIndex(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", l.Index.Path, err)
	}
	return index, nil
}

// Chart reads the package of a chart of the index.
func (c *Client) Chart(ctx context.Context, v *ChartVersion) ([]byte, error) {
	at, err := c.InCharts(v.URLs[0])
	if err != nil {
		return nil, err
	}
	return c.checked(ctx, at, v.Digest)
}

// InCharts is the address of a path of the Helm repository.
func (c *Client) InCharts(path string) (*url.URL, error) {
	charts, err := c.base.Parse(ChartsPath + "/")
	if err != nil {
		return nil, err
	}
	return charts.Parse(path)
}

// Get reads the file at an address, without a check of what it has.
func (c *Client) Get(ctx context.Context, at *url.URL) ([]byte, error) {
	wait := c.Wait
	for try := 1; ; try++ {
		data, again, err := c.once(ctx, at)
		if err == nil || !again || try == 3 {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
			wait *= 2
		}
	}
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	at, err := c.base.Parse(path)
	if err != nil {
		return nil, err
	}
	return c.Get(ctx, at)
}

func (c *Client) checked(ctx context.Context, at *url.URL, digest string) ([]byte, error) {
	data, err := c.Get(ctx, at)
	if err != nil {
		return nil, err
	}
	if got := Digest(data); got != digest {
		return nil, fmt.Errorf("%s has the SHA-256 %s, not %s", at, got, digest)
	}
	return data, nil
}

// once asks once, and says whether it is worth another time.
func (c *Client) once(ctx context.Context, at *url.URL) (data []byte, again bool, err error) {
	if err := secure(at); err != nil {
		return nil, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at.String(), nil)
	if err != nil {
		return nil, false, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, false, fmt.Errorf("%s: %w", at, ErrNotThere)
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusGone:
		return nil, false, fmt.Errorf("%w: %s answers %s: %w", ErrUnreachable, at, resp.Status, ErrRefused)
	case resp.StatusCode != http.StatusOK:
		return nil, resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests, fmt.Errorf("%w: %s answers %s", ErrUnreachable, at, resp.Status)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
	if err != nil {
		return nil, true, fmt.Errorf("%w: %s: %w", ErrUnreachable, at, err)
	}
	if len(data) > maxFile {
		return nil, false, fmt.Errorf("%s has more than %d bytes", at, maxFile)
	}
	return data, false, nil
}
