package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"gitkite/internal/history"
)

type request struct {
	path     string
	sequence uint64
}

type workspace struct {
	current               request
	load                  *ui.EffectState[[]history.Commit, request]
	loadNav               *ui.EffectState[navigationData, request]
	nav                   navigation
	loading               bool
	history               func()
	problem               string
	notice                string
	recent                []string
	recentFile            string
	version               string
	repoMenu              bool
	leftSplit, rightSplit ui.SplitterState
	hideDetail            bool
	restoreID             string
	messages              ui.Toaster
}

func Run(repo, version string) error {
	var file string
	if dir, err := os.UserConfigDir(); err == nil {
		file = filepath.Join(dir, "GitKite", "recent.json")
	}
	w := newWorkspace(repo, version, file)
	return desktop.Run(w.config(), w.page())
}

func newWorkspace(path, version, file string) *workspace {
	w := &workspace{version: version, recentFile: file}
	w.leftSplit.Pos = 236
	w.rightSplit.Ratio = 0.68
	if data, err := os.ReadFile(file); err == nil {
		var paths []string
		if json.Unmarshal(data, &paths) == nil {
			w.recent = paths[:min(len(paths), recentLimit)]
		}
	}
	w.load = ui.NewEffectKeyed(func(ctx context.Context, key request) ([]history.Commit, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return history.Read(ctx, key.path)
	})
	w.loadNav = ui.NewEffectKeyed(readNavigation)
	if path != "" {
		w.open(path)
	}
	return w
}

const recentLimit = 5

func (w *workspace) saveRecent() {
	if w.recentFile == "" {
		return
	}
	data, err := json.Marshal(w.recent)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(w.recentFile), 0700)
	}
	if err == nil {
		err = os.WriteFile(w.recentFile, data, 0600)
	}
	if err != nil {
		w.notice = "无法保存最近打开的仓库。"
	}
}

func (w *workspace) open(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		w.notice = err.Error()
		return
	}
	w.current = request{abs, w.current.sequence + 1}
	w.nav = navigation{}
	w.restoreID = ""
	w.repoMenu = false
	w.loading, w.history = true, nil
	w.problem, w.notice = "", ""
}

func (w *workspace) choose() {
	path, err := app.OpenDirectory(app.OpenDirectoryOptions{Title: "选择本地 Git 仓库"})
	if errors.Is(err, app.ErrCanceled) {
		return
	}
	if err != nil {
		w.notice = err.Error()
	} else if path != "" {
		w.open(path)
	}
}

func (w *workspace) config() app.Config {
	return app.Config{Title: "GitKite", Width: 1120, Height: 740, MinWidth: 540, MinHeight: 510,
		WindowMode: app.WindowCustomTitlebar, TitlebarHeight: titleHeight, ClearColor: app.Color{Red: 16.0 / 255, Green: 20.0 / 255, Blue: 28.0 / 255, Alpha: 1}, Icon: windowIcon(),
		OnFileDrop: func(e gfx.FileDropEvent) gfx.EventResult {
			if e.Phase == gfx.FileDropDrop {
				if len(e.Paths) == 1 {
					w.open(e.Paths[0])
				} else {
					w.notice = "请拖入一个仓库文件夹。"
				}
			}
			return gfx.EventResult{Handled: true, Repaint: e.Phase == gfx.FileDropDrop}
		},
	}
}

func (w *workspace) page() ui.PageConfig {
	theme := workbenchTheme()
	return ui.PageConfig{View: w.view, Theme: &theme, EllipsisTooltips: true}
}

func (w *workspace) update() {
	// Viva cancels the previous effect and only delivers the current key.
	ui.Effect(w.load, w.current)
	commits, err, ready := w.load.Take()
	if !ready {
		return
	}
	w.loading = false
	if err != nil {
		w.problem = err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			w.problem = "读取超时，请检查仓库路径后重试。"
		}
		return
	}
	if len(commits) > 0 {
		w.history = w.historyView(commits, history.ReadDetail)
	}
	path := w.current.path
	if len(w.recent) == 0 || w.recent[0] != path {
		w.recent = slices.DeleteFunc(w.recent, func(p string) bool { return p == path })
		w.recent = append([]string{path}, w.recent[:min(len(w.recent), recentLimit-1)]...)
		w.saveRecent()
	}
}
