package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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
	order    history.Order
}

type workspace struct {
	writing bool
	quick   quickBar
	avatars avatarBook
	*projectTab
	tabs                []*projectTab
	nextID              int
	sequence            uint64
	recent              []string
	recentFile, version string
	repoMenu, tabMenu   bool
	messages            ui.Toaster
	load                *ui.EffectState[[]history.Commit, request]
	loadNav             *ui.EffectState[navigationData, request]
}

type projectTab struct {
	commit                      commitPanel
	columns                     columnSettings
	id                          int
	activation                  int
	current                     request
	nav                         navigation
	loading                     bool
	history                     func()
	problem                     string
	notice                      string
	leftSplit, rightSplit       sideSplit
	stackSplit                  ui.SplitterState
	metadataSplit, compactSplit heightSplit
	hideDetail                  bool
	flatFiles                   bool
	filesDescending             bool
	allFiles                    bool
	restoreID                   string
}

func Run(repo, version string) error {
	var file string
	if dir, err := os.UserConfigDir(); err == nil {
		file = filepath.Join(dir, "GitKite", "recent.json")
	}
	w := newWorkspace(repo, version, file)
	w.avatars.initOnline()
	return desktop.Run(w.config(), w.page())
}

func newWorkspace(path, version, file string) *workspace {
	w := &workspace{version: version, recentFile: file}
	if file != "" {
		w.avatars.dir = filepath.Join(filepath.Dir(file), "avatars")
	}
	w.avatars.load()
	w.quick.load(file)
	w.newTab()
	if data, err := os.ReadFile(file); err == nil {
		var paths []string
		if json.Unmarshal(data, &paths) == nil {
			w.recent = paths[:min(len(paths), recentLimit)]
		}
	}
	w.load = ui.NewEffectKeyed(func(ctx context.Context, key request) ([]history.Commit, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return key.order.Read(ctx, key.path)
	})
	w.loadNav = ui.NewEffectKeyed(readNavigation)
	if path != "" {
		w.open(path)
	}
	return w
}

const recentLimit = 5

func saveConfig(name string, data []byte) error {
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".gitkite-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), name)
}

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

func (w *workspace) activate(tab *projectTab) {
	w.repoMenu, w.tabMenu = false, false
	tab.nav.repoMenu, tab.nav.branchMenu = false, false
	if tab != w.projectTab {
		w.projectTab = tab
		tab.activation++
	}
}

func (w *workspace) newTab() {
	for _, tab := range w.tabs {
		if tab.current.path == "" {
			w.activate(tab)
			return
		}
	}
	w.nextID++
	tab := &projectTab{id: w.nextID, commit: newCommitPanel()}
	tab.leftSplit.Pos = 236
	tab.rightSplit.Ratio = 0.68
	tab.stackSplit.Ratio = 0.5
	w.tabs = append(w.tabs, tab)
	w.activate(tab)
}

func (w *workspace) closeTab(tab *projectTab) {
	i := slices.Index(w.tabs, tab)
	if i < 0 {
		return
	}
	w.tabs = slices.Delete(w.tabs, i, i+1)
	if len(w.tabs) == 0 {
		w.newTab()
	} else if tab == w.projectTab {
		w.activate(w.tabs[min(i, len(w.tabs)-1)])
	}
}

func (w *workspace) cycle(step int) {
	i := slices.Index(w.tabs, w.projectTab)
	w.activate(w.tabs[(i+step+len(w.tabs))%len(w.tabs)])
}

func (w *workspace) open(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		w.notice = err.Error()
		return
	}
	for _, tab := range w.tabs {
		if tab.current.path == abs || runtime.GOOS == "windows" && strings.EqualFold(tab.current.path, abs) {
			if w.current.path == "" {
				w.closeTab(w.projectTab)
			}
			w.activate(tab)
			return
		}
	}
	w.newTab()
	w.current.path = abs
	w.reload("")
}

func (w *workspace) reload(id string) {
	w.commit.reset()
	w.commit.empty = nil
	w.sequence++
	w.current.sequence = w.sequence
	w.nav = navigation{hidden: w.nav.hidden, narrowOpen: w.nav.narrowOpen}
	w.restoreID = id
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
		OnCloseRequest: func(allow func()) {
			if !w.writing {
				allow()
			}
		},
		WindowMode: app.WindowCustomTitlebar, TitlebarHeight: titleHeight, ClearColor: app.Color{Red: 16.0 / 255, Green: 20.0 / 255, Blue: 28.0 / 255, Alpha: 1}, Icon: windowIcon(),
		OnFileDrop: func(e gfx.FileDropEvent) gfx.EventResult {
			if w.writing {
				return gfx.EventResult{Handled: true}
			}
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
	} else {
		w.commit.empty = &historyPage{repo: w.current.path, diff: newDiffView()}
	}
	path := w.current.path
	if len(w.recent) == 0 || w.recent[0] != path {
		w.recent = slices.DeleteFunc(w.recent, func(p string) bool { return p == path })
		w.recent = append([]string{path}, w.recent[:min(len(w.recent), recentLimit-1)]...)
		w.saveRecent()
	}
}
