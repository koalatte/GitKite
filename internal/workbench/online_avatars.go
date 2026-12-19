package workbench

import (
	"context"
	"crypto/sha256"
	"fmt"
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
	load    *ui.EffectState[gfx.Bitmap, string]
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
	a.online = !a.online
	if a.dir == "" {
		return nil
	}
	return saveConfig(filepath.Join(a.dir, "online"), []byte(fmt.Sprint(a.online)))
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
	return fmt.Sprintf("https://www.gravatar.com/avatar/%x?s=80&d=404", sha256.Sum256([]byte(email)))
}

func (c avatarClient) fetch(ctx context.Context, email string) (gfx.Bitmap, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return gfx.Bitmap{}, ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, avatarURL(email), nil)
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
func (a *avatarBook) photo(key, email string) gfx.Bitmap {
	if local := a.images[key]; local.Width > 0 || !a.online || !strings.Contains(email, "@") {
		return local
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
	ui.Effect(entry.load, strings.ToLower(strings.TrimSpace(email)))
	if photo, err, done := entry.load.Take(); done {
		entry.load = nil
		if err == nil {
			entry.photo = photo
			entry.expires = now.Add(time.Hour)
		} else {
			entry.expires = now.Add(time.Minute)
		}
		ui.CurrentFrame().RequestRelayout()
	}
	return entry.photo
}
