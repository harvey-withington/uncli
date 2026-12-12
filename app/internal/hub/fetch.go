package hub

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// UNCLI reads the hub's index from its release, keeps the last copy it
// read (with its ETag, so an unchanged index costs a 304), and ships a
// copy of its own for the first run and for offline. An index that can't
// be read never replaces a good copy.

//go:embed shipped/index.json
var shipped []byte

const maxIndex = 16 << 20

// Client reads the hub's index.
type Client struct {
	Dir  string // where the last copy is kept
	URL  string // IndexURL; tests change it
	HTTP *http.Client

	mu sync.Mutex
}

func NewClient(dir string) *Client {
	return &Client{Dir: dir, URL: IndexURL, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Copy is the index UNCLI has, and where it came from.
type Copy struct {
	Index   Index
	Fetched time.Time // when it was read from the hub; zero for the shipped copy
	Error   string    // why the last refresh failed, if it did
}

type meta struct {
	ETag    string    `json:"etag"`
	Fetched time.Time `json:"fetched"`
}

func (c *Client) indexPath() string { return filepath.Join(c.Dir, "index.json") }
func (c *Client) metaPath() string  { return filepath.Join(c.Dir, "meta.json") }

// Current is the last copy read from the hub, or the shipped one.
func (c *Client) Current() Copy {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current()
}

func (c *Client) current() Copy {
	if b, err := os.ReadFile(c.indexPath()); err == nil {
		if idx, err := ParseIndex(b); err == nil {
			var m meta
			if raw, err := os.ReadFile(c.metaPath()); err == nil {
				_ = json.Unmarshal(raw, &m)
			}
			return Copy{Index: idx, Fetched: m.Fetched}
		}
	}
	idx, err := ParseIndex(shipped)
	if err != nil {
		return Copy{Index: Index{Format: Format}, Error: err.Error()}
	}
	return Copy{Index: idx}
}

// Refresh reads the index from the hub, keeps it if it's sound, and
// returns the copy UNCLI has after (with the error, when it failed).
func (c *Client) Refresh(ctx context.Context) Copy {
	c.mu.Lock()
	defer c.mu.Unlock()
	err := c.fetch(ctx)
	cur := c.current()
	if err != nil {
		cur.Error = err.Error()
	}
	return cur
}

func (c *Client) fetch(ctx context.Context) error {
	var m meta
	if raw, err := os.ReadFile(c.metaPath()); err == nil {
		_ = json.Unmarshal(raw, &m)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return err
	}
	if _, err := os.Stat(c.indexPath()); err == nil && m.ETag != "" {
		req.Header.Set("If-None-Match", m.ETag)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach the plugin hub: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		m.Fetched = time.Now()
		return c.writeMeta(m)
	case http.StatusOK:
	default:
		return fmt.Errorf("the plugin hub answered %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxIndex+1))
	if err != nil {
		return err
	}
	if len(b) > maxIndex {
		return errors.New("the plugin hub's index is too big")
	}
	if _, err := ParseIndex(b); err != nil {
		return err
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	tmp := c.indexPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, c.indexPath()); err != nil {
		return err
	}
	return c.writeMeta(meta{ETag: resp.Header.Get("ETag"), Fetched: time.Now()})
}

func (c *Client) writeMeta(m meta) error {
	b, _ := json.Marshal(m)
	return os.WriteFile(c.metaPath(), b, 0o644)
}
