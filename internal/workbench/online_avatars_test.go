package workbench

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"gitkite/internal/history"
)

type avatarTransport func(*http.Request) (*http.Response, error)

func (f avatarTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitHubAvatarURL(t *testing.T) {
	for email, account := range map[string]string{
		"49699333+dependabot[bot]@users.noreply.github.com": "u/49699333",
		" GitHub-Actions[bot]@users.noreply.github.com ":    "github-actions%5Bbot%5D",
		"octocat@users.noreply.github.com":                  "octocat",
	} {
		if got := avatarURL(email); got != "https://avatars.githubusercontent.com/"+account+"?s=80" {
			t.Errorf("%q: unexpected avatar URL %s", email, got)
		}
	}
	if got := avatarURL("123+name[bot]@example.org"); !strings.HasPrefix(got, "https://www.gravatar.com/avatar/") {
		t.Errorf("unexpected service for custom domain: %s", got)
	}
}

func TestOnlineAvatars(t *testing.T) {
	const email = "583231+octocat@users.noreply.github.com"
	w := newWorkspace("", "dev", filepath.Join(t.TempDir(), "recent.json"))
	w.current.path = "demo"
	w.avatars.initOnline()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 12, 12))); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	w.avatars.client.http.Transport = avatarTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		code := http.StatusOK
		switch r.URL.Host {
		case "avatars.githubusercontent.com":
			if r.URL.Path != "/u/583231" {
				t.Errorf("wrong path: %s", r.URL.Path)
			}
		case "www.gravatar.com":
			if strings.Contains(r.URL.String(), "example") || len(strings.TrimPrefix(r.URL.Path, "/avatar/")) != 64 {
				t.Error("expected email digest")
			}
			code = http.StatusNotFound
		default:
			t.Error("unexpected avatar service")
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(data.Bytes()))}, nil
	})
	rows := []history.Commit{{ID: "a", Author: "Octo", Email: email}, {ID: "b", Author: "Octo", Email: strings.ToUpper(email)}, {ID: "c", Author: "Ada", Email: "ada@example.invalid"}}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	if err := s.WaitFor(func(app.Snapshot) bool {
		a := w.avatars.remote[w.avatars.path(email)]
		b := w.avatars.remote[w.avatars.path(rows[2].Email)]
		return a != nil && a.photo.Width == 80 && b != nil && b.load == nil && b.photo.Width == 0
	}, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected one fetch per email, got %d", calls.Load())
	}
	clickLabel(t, s, "仓库菜单")
	clickLabel(t, s, "自动加载作者头像")
	if w.avatars.online || w.avatars.photo(w.avatars.path(email), email).Width != 0 {
		t.Fatal("online photo still visible")
	}
	restored := avatarBook{dir: w.avatars.dir}
	restored.initOnline()
	if restored.online {
		t.Fatal("offline preference lost")
	}
}
