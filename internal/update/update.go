// Package update asks GitHub, at most once a day and only when the user has
// turned it on, whether a newer AgentSemaphore release exists. It sends a
// plain HTTPS request to the public releases API: no identifiers, no data
// about the user or their agents. The answer is cached next to the settings.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ReleasesAPI is the public list of releases (newest first).
const ReleasesAPI = "https://api.github.com/repos/LuisPuertollano/AgentSemaphore/releases?per_page=20"

// releasePagePrefix: only release pages of this repository are ever opened.
const releasePagePrefix = "https://github.com/LuisPuertollano/AgentSemaphore/releases/"

// Every is how often GitHub is asked.
const Every = 24 * time.Hour

// CacheFile is kept in the settings folder.
const CacheFile = "update.json"

// Release is the newest release found.
type Release struct {
	Tag string `json:"tag"`
	URL string `json:"url"`
}

type cache struct {
	Checked time.Time `json:"checked"`
	Latest  Release   `json:"latest"`
}

// Newest picks, from the API answer, the newest release the user of version
// current should hear about: drafts never; pre-releases only when current is
// itself a pre-release. It fails on anything it cannot read.
func Newest(body []byte, current string) (Release, error) {
	var list []struct {
		Tag        string `json:"tag_name"`
		URL        string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return Release{}, fmt.Errorf("releases: %w", err)
	}
	cur, ok := parse(current)
	if !ok {
		return Release{}, fmt.Errorf("version %q is not a release", current)
	}
	var best Release
	var bestV version
	for _, r := range list {
		v, ok := parse(r.Tag)
		if !ok || r.Draft || (r.Prerelease || v.pre != "") && cur.pre == "" || !strings.HasPrefix(r.URL, releasePagePrefix) {
			continue
		}
		if best.Tag == "" || compare(v, bestV) > 0 {
			best, bestV = Release{Tag: r.Tag, URL: r.URL}, v
		}
	}
	return best, nil
}

// Newer reports whether tag is a newer version than current.
func Newer(tag, current string) bool {
	a, ok1 := parse(tag)
	b, ok2 := parse(current)
	return ok1 && ok2 && compare(a, b) > 0
}

// Checker does the daily check. The zero value is not usable; use New.
type Checker struct {
	Dir     string // settings folder
	Current string // this build's version
	Client  *http.Client
	URL     string
	Now     func() time.Time
}

// New returns a checker for this build.
func New(dir, current string) *Checker {
	return &Checker{Dir: dir, Current: current, Client: &http.Client{Timeout: 20 * time.Second}, URL: ReleasesAPI, Now: time.Now}
}

// Available returns the newer release to show, if any, from the cache only.
func (c *Checker) Available() (Release, bool) {
	k := c.read()
	if k.Latest.Tag != "" && Newer(k.Latest.Tag, c.Current) && strings.HasPrefix(k.Latest.URL, releasePagePrefix) {
		return k.Latest, true
	}
	return Release{}, false
}

// Due reports whether the last check is older than Every (or never happened,
// or the clock went back).
func (c *Checker) Due() bool {
	k := c.read()
	now := c.Now()
	return k.Checked.IsZero() || now.Sub(k.Checked) >= Every || k.Checked.After(now)
}

// Check asks GitHub once and caches the answer. A failure is also recorded as
// a check, so a machine without network asks once a day, not on every tick.
func (c *Checker) Check(ctx context.Context) error {
	k := c.read()
	k.Checked = c.Now()
	defer func() { c.write(k) }()
	if _, ok := parse(c.Current); !ok {
		return fmt.Errorf("version %q is not a release: no check", c.Current)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "AgentSemaphore-update-check")
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("releases: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	r, err := Newest(body, c.Current)
	if err != nil {
		return err
	}
	k.Latest = r
	return nil
}

func (c *Checker) read() cache {
	var k cache
	data, err := os.ReadFile(filepath.Join(c.Dir, CacheFile))
	if err == nil && json.Unmarshal(data, &k) != nil {
		k = cache{}
	}
	return k
}

func (c *Checker) write(k cache) {
	data, _ := json.Marshal(k)
	if err := os.MkdirAll(c.Dir, 0o755); err == nil {
		os.WriteFile(filepath.Join(c.Dir, CacheFile), data, 0o644)
	}
}

// version is MAJOR.MINOR.PATCH with an optional pre-release ("alpha.7").
type version struct {
	num [3]int
	pre string
}

func parse(s string) (version, bool) {
	s = strings.TrimPrefix(s, "v")
	var v version
	core, pre, _ := strings.Cut(s, "-")
	if i := strings.IndexByte(pre, '+'); i >= 0 {
		pre = pre[:i]
	}
	if i := strings.IndexByte(core, '+'); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.num[i] = n
	}
	v.pre = pre
	return v, true
}

// compare follows semantic versioning precedence.
func compare(a, b version) int {
	for i := range a.num {
		if a.num[i] != b.num[i] {
			return sign(a.num[i] - b.num[i])
		}
	}
	switch {
	case a.pre == b.pre:
		return 0
	case a.pre == "":
		return 1
	case b.pre == "":
		return -1
	}
	x, y := strings.Split(a.pre, "."), strings.Split(b.pre, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		nx, ex := strconv.Atoi(x[i])
		ny, ey := strconv.Atoi(y[i])
		switch {
		case ex == nil && ey == nil:
			return sign(nx - ny)
		case ex == nil:
			return -1
		case ey == nil:
			return 1
		case x[i] < y[i]:
			return -1
		default:
			return 1
		}
	}
	return sign(len(x) - len(y))
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
