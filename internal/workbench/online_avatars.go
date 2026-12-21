package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type remoteAvatar struct {
	photo   gfx.Bitmap
	load    *ui.EffectState[gfx.Bitmap, avatarRequest]
	expires time.Time
	touched time.Time
}

type avatarClient struct {
	http  *http.Client
	slots chan struct{}
}

func (a *avatarBook) initOnline() {
	a.remote = make(map[string]*remoteAvatar)
	a.client = avatarClient{
		slots: make(chan struct{}, 4),
		http: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) < 3 && req.URL.Scheme == "https" && (req.URL.Host == "gravatar.com" || req.URL.Host == "www.gravatar.com" || req.URL.Host == "secure.gravatar.com") {
				return nil
			}
			return http.ErrUseLastResponse
		}},
	}
	a.online = true
	if a.dir != "" {
		data, err := os.ReadFile(filepath.Join(a.dir, "online"))
		a.online = os.IsNotExist(err) || string(data) == "true"
	}
}

func (a *avatarBook) toggleOnline() error {
	if a.dir != "" {
		if err := saveConfig(filepath.Join(a.dir, "online"), []byte(fmt.Sprint(!a.online))); err != nil {
			return err
		}
	}
	a.online = !a.online
	if !a.online {
		clear(a.remote)
	}
	return nil
}

var githubEmail = regexp.MustCompile(`^([0-9]+[+])?([a-z0-9][a-z0-9-]{0,38}(?:\[bot\])?)@users[.]noreply[.]github[.]com$`)

func avatarURL(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if m := githubEmail.FindStringSubmatch(email); m != nil {
		account := url.PathEscape(m[2])
		if m[1] != "" {
			account = "u/" + strings.TrimSuffix(m[1], "+")
		}
		return "https://avatars.githubusercontent.com/" + account + "?s=80"
	}
	return gravatarURL(email)
}

func gravatarURL(email string) string {
	return fmt.Sprintf("https://www.gravatar.com/avatar/%x?s=80&d=404", sha256.Sum256([]byte(email)))
}

type avatarRequest struct {
	email, project, commit string
	provider               avatarProvider
}

func (c avatarClient) fetch(ctx context.Context, author avatarRequest) (gfx.Bitmap, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return gfx.Bitmap{}, ctx.Err()
	}
	if author.provider == gravatarOnly {
		return c.download(ctx, gravatarURL(author.email))
	}
	if author.provider == automatic || githubEmail.MatchString(author.email) {
		image, err := c.download(ctx, avatarURL(author.email))
		if err == nil || ctx.Err() != nil || author.commit == "" {
			return image, err
		}
	}
	if author.commit == "" {
		return gfx.Bitmap{}, fmt.Errorf("GitHub author unavailable")
	}
	// A public commit can identify a GitHub account even without a Gravatar.
	endpoint := "https://api.github.com/repos/" + author.project + "/commits/" + author.commit
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := c.http.Do(req)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	defer res.Body.Close()
	var commit struct{ Author struct{ ID int64 } }
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&commit) != nil || commit.Author.ID <= 0 {
		return gfx.Bitmap{}, fmt.Errorf("GitHub author unavailable (HTTP %d)", res.StatusCode)
	}
	return c.download(ctx, fmt.Sprintf("https://avatars.githubusercontent.com/u/%d?s=80", commit.Author.ID))
}

func (c avatarClient) download(ctx context.Context, address string) (gfx.Bitmap, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	req.Header.Set("Accept", "image/png, image/jpeg")
	res, err := c.http.Do(req)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return gfx.Bitmap{}, fmt.Errorf("avatar: HTTP %d", res.StatusCode)
	}
	img, err := decodePhoto(res.Body)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	return bitmap(img), nil
}

// Each visible author shares one effect across graph rows and the detail panel.
func (w *workspace) authorPhoto(email string) gfx.Bitmap {
	a := &w.avatars
	if !a.online || !strings.Contains(email, "@") {
		return gfx.Bitmap{}
	}
	email = strings.ToLower(strings.TrimSpace(email))
	key := email
	author := avatarRequest{email: email, provider: w.prefs.Provider}
	if w.prefs.lookupGitHub() && !githubEmail.MatchString(email) {
		if w.current.sequence > 0 && !w.authorsReady {
			return gfx.Bitmap{}
		}
		if commit := w.authors.Commits[email]; commit != "" {
			author.project, author.commit = w.authors.Project, commit
			key += ":" + author.project
		}
	}
	if author.provider == githubOnly && author.commit == "" && !githubEmail.MatchString(email) {
		return gfx.Bitmap{}
	}
	now := time.Now()
	entry := a.remote[key]
	if entry == nil {
		if len(a.remote) >= 256 {
			var oldest string
			for k, v := range a.remote {
				if oldest == "" || v.touched.Before(a.remote[oldest].touched) {
					oldest = k
				}
			}
			delete(a.remote, oldest)
		}
		entry = &remoteAvatar{}
		a.remote[key] = entry
	}
	entry.touched = now
	if now.Before(entry.expires) {
		return entry.photo
	}
	if entry.load == nil {
		entry.load = ui.NewEffectKeyed(a.client.fetch)
	}
	ui.Effect(entry.load, author)
	if photo, err, done := entry.load.Take(); done {
		entry.load = nil
		if err == nil {
			entry.photo = photo
			entry.expires = now.Add(time.Hour)
			if photo.Width > 0 {
				ui.CurrentFrame().RequestRelayout()
			}
		} else {
			entry.expires = now.Add(time.Minute)
		}
	}
	return entry.photo
}
