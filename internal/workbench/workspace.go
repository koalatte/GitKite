package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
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

type folderRequest struct {
	clone             *cloneDialog
	title             string
	tabID, activation int
	current           request
}

type workspace struct {
	reclaim      *time.Timer
	settingsOpen bool
	section      string
	prefs        preferences
	theme        gfx.Theme
	english      bool
	wheel        historyWheel
	diffWheelID  string
	diffWheelSeq uint64
	clone        *cloneDialog
	writing      bool
	quick        quickBar
	avatars      avatarBook
	*projectTab
	tabs                []*projectTab
	nextID              int
	sequence            uint64
	recent              []string
	recentFile, version string
	repoMenu, tabMenu   bool
	messages            ui.Toaster
	choosing            *folderRequest
	pickDirectory       *ui.EffectState[string, *folderRequest]
	load                *ui.EffectState[[]history.Commit, request]
	loadNav             *ui.EffectState[navigationData, request]
	watch               *ui.EffectState[string, history.CheckoutWatch]
	loadAuthors         *ui.EffectState[history.GitHubAuthors, request]
}

type projectTab struct {
	diff                        *diffView
	commit                      commitPanel
	columns                     columnSettings
	id                          int
	activation                  int
	current                     request
	nav                         navigation
	authors                     history.GitHubAuthors
	authorsReady                bool
	loading                     bool
	offerInit                   bool
	initialize                  *ui.EffectState[struct{}, string]
	restoring                   bool
	opened                      bool
	fromSession                 bool
	deferred                    bool
	history                     func()
	hist                        *historyPage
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
	page := ui.NewPage(w.page())
	defer page.Close()
	return app.RunCanvas(w.windowConfig(page), new(gfx.Canvas))
}

func (w *workspace) windowConfig(page *ui.Page) app.Config {
	config := desktop.Configure(page, w.config())
	config.OnScroll = func(event gfx.ScrollEvent) gfx.EventResult {
		if w.prefs.NoSmooth || w.settingsOpen {
			return page.Wheel(event)
		}
		return w.wheel.scroll(page, event)
	}
	pointer := config.OnPointer
	config.OnPointer = func(event gfx.PointerEvent) gfx.EventResult {
		if event.Kind == gfx.PointerDown {
			w.wheel.stop()
		}
		return pointer(event)
	}
	stopOnKey := func(handle func(gfx.KeyEvent) gfx.EventResult) func(gfx.KeyEvent) gfx.EventResult {
		return func(event gfx.KeyEvent) gfx.EventResult {
			if !event.Release {
				w.wheel.stop()
			}
			return handle(event)
		}
	}
	config.OnKey = stopOnKey(config.OnKey)
	config.OnShortcut = stopOnKey(config.OnShortcut)
	return config
}

func newWorkspace(path, version, file string) *workspace {
	w := &workspace{version: version, recentFile: file}
	if file != "" {
		language, _ := os.ReadFile(w.languageFile())
		w.english = string(language) == "en"
		w.avatars.dir = filepath.Join(filepath.Dir(file), "avatars")
	}
	w.prefs = loadPreferences(file)
	w.quick.load(file)
	w.newTab()
	if data, err := os.ReadFile(file); err == nil {
		var paths []string
		if json.Unmarshal(data, &paths) == nil {
			w.recent = paths[:min(len(paths), recentLimit)]
		}
	}
	// AppKit's runModal pumps window events. Let Viva dispatch the panel to
	// the main thread outside the paint that delivered the original click.
	w.pickDirectory = ui.NewEffectKeyed(func(ctx context.Context, origin *folderRequest) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return app.OpenDirectory(app.OpenDirectoryOptions{Title: origin.title})
	})
	w.load = ui.NewEffectKeyed(func(ctx context.Context, key request) ([]history.Commit, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return key.order.ReadSummaries(ctx, key.path)
	})
	w.loadNav = ui.NewEffectKeyed(readNavigation)
	w.watch = ui.NewEffectKeyed(func(ctx context.Context, watch history.CheckoutWatch) (string, error) { return watch.Wait(ctx) })
	w.loadAuthors = ui.NewEffectKeyed(func(ctx context.Context, key request) (history.GitHubAuthors, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return history.ReadGitHubAuthors(ctx, key.path)
	})
	if path != "" {
		w.open(path)
	} else if !w.prefs.StartHome && !w.restoreSession() && len(w.recent) > 0 && filepath.IsAbs(w.recent[0]) {
		w.open(w.recent[0])
		w.restoring = w.loading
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

func (w *workspace) setRecent(paths []string) {
	if w.recentFile != "" {
		data, err := json.Marshal(paths)
		if err == nil {
			err = saveConfig(w.recentFile, data)
		}
		if err != nil {
			w.notice = w.tr(recentSaveError) + w.errorText(err)
			return
		}
	}
	w.recent = paths
	if w.notice == "" || strings.HasPrefix(w.notice, w.tr(recentSaveError)) {
		w.notice = ""
	}
}

func samePath(a, b string) bool {
	if a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b) {
		return true
	}
	if a == "" || b == "" {
		return false
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

func (w *workspace) remember(path string) {
	if len(w.recent) > 0 && samePath(w.recent[0], path) {
		return
	}
	paths := []string{path}
	for _, other := range w.recent {
		if !samePath(other, path) && len(paths) < recentLimit {
			paths = append(paths, other)
		}
	}
	w.setRecent(paths)
}

func (w *workspace) activate(tab *projectTab) {
	if w.writing {
		return
	}
	w.repoMenu, w.tabMenu = false, false
	tab.nav.repoMenu, tab.nav.branchMenu = false, false
	if tab == w.projectTab {
		return
	}
	if w.projectTab != nil && w.hist != nil {
		w.hist.suspendSearch()
	}
	w.projectTab = tab
	w.wheel = historyWheel{}
	tab.activation++
	if tab.deferred {
		tab.deferred = false
		w.reload("")
		w.saveSession()
		return
	}
	if tab.opened && containsPath(w.recent, tab.current.path) {
		w.remember(tab.current.path)
	}
	if tab.inSession() {
		w.saveSession()
	}
}

func (w *workspace) createTab() *projectTab {
	w.nextID++
	tab := &projectTab{id: w.nextID, commit: newCommitPanel()}
	w.prefs.applyDefaults(tab)
	tab.leftSplit.Pos = 236
	tab.rightSplit.Ratio = 0.68
	tab.stackSplit.Ratio = 0.5
	return tab
}

func (w *workspace) newTab() {
	if w.writing {
		return
	}
	for _, tab := range w.tabs {
		if tab.current.path == "" {
			w.activate(tab)
			return
		}
	}
	tab := w.createTab()
	w.tabs = append(w.tabs, tab)
	w.activate(tab)
}

// Coalesce bursts of closes and let the next frame replace the old draw callbacks.
func (w *workspace) reclaimMemory() {
	if w.reclaim == nil {
		w.reclaim = time.AfterFunc(time.Second, debug.FreeOSMemory)
	} else {
		w.reclaim.Reset(time.Second)
	}
}

func (tab *projectTab) releaseHistory() bool {
	had := tab.hist != nil || tab.history != nil
	if tab.hist != nil {
		tab.hist.release()
		tab.hist = nil
	}
	tab.history = nil
	return had
}

func (w *workspace) releaseTab(tab *projectTab) {
	// The last frame's menu and list callbacks can outlive the tab.
	had := tab.releaseHistory()
	if tab.commit.empty != nil {
		tab.commit.empty.release()
		tab.commit.empty = nil
		had = true
	}
	if tab.diff != nil {
		tab.diff.release()
		tab.diff = nil
		had = true
	}
	if had {
		w.reclaimMemory()
	}
	*tab = projectTab{}
}

func (w *workspace) closeTab(tab *projectTab) {
	if w.writing {
		return
	}
	i := slices.Index(w.tabs, tab)
	if i < 0 {
		return
	}
	w.tabs = slices.Delete(w.tabs, i, i+1)
	saved := false
	if len(w.tabs) == 0 {
		w.newTab()
	} else if tab == w.projectTab {
		next := w.tabs[min(i, len(w.tabs)-1)]
		saved = next.inSession()
		w.activate(next)
	}
	if tab.inSession() && !saved {
		w.saveSession()
	}
	w.releaseTab(tab)
}

func (w *workspace) closeOtherTabs(tab *projectTab) {
	if w.writing {
		return
	}
	if slices.Index(w.tabs, tab) < 0 {
		return
	}
	hadPersisted := false
	for _, other := range w.tabs {
		if other != tab {
			hadPersisted = hadPersisted || other.inSession()
			w.releaseTab(other)
		}
	}
	saved := w.projectTab != tab && tab.inSession()
	w.tabs = []*projectTab{tab}
	w.activate(tab)
	if hadPersisted && !saved {
		w.saveSession()
	}
}

func (w *workspace) cycle(step int) {
	i := slices.Index(w.tabs, w.projectTab)
	w.activate(w.tabs[(i+step+len(w.tabs))%len(w.tabs)])
}

func (w *workspace) open(path string) {
	if w.writing {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		w.notice = w.errorText(err)
		return
	}
	for _, tab := range w.tabs {
		if samePath(tab.current.path, abs) {
			previous := w.projectTab
			w.activate(tab)
			if previous.current.path == "" {
				w.closeTab(previous)
			}
			if tab.opened && !containsPath(w.recent, tab.current.path) {
				w.remember(tab.current.path)
			}
			return
		}
	}
	w.newTab()
	w.current.path = abs
	w.reload("")
}

func (w *workspace) reload(id string) {
	if w.writing {
		return
	}
	w.wheel = historyWheel{}
	had := w.projectTab.releaseHistory()
	w.commit.reset()
	if w.commit.empty != nil {
		w.commit.empty.release()
		w.commit.empty = nil
		had = true
	}
	w.sequence++
	w.current.sequence = w.sequence
	if w.diff != nil {
		w.diff.release()
		w.diff = nil
		had = true
	}
	if had {
		w.reclaimMemory()
	}
	w.nav = navigation{flatRemotes: w.prefs.FlatRemotes, hidden: w.nav.hidden, narrowOpen: w.nav.narrowOpen}
	w.restoreID = id
	w.repoMenu = false
	w.authors, w.authorsReady = history.GitHubAuthors{}, false
	w.offerInit = false
	w.loading = true
	w.problem, w.notice = "", ""
}

func (w *workspace) choose() {
	if w.choosing == nil && !w.writing {
		title := w.tr("选择本地 Git 仓库")
		if w.clone != nil {
			title = w.tr("选择克隆目标目录")
		}
		w.choosing = &folderRequest{tabID: w.id, activation: w.activation, current: w.current, clone: w.clone, title: title}
	}
}

func (w *workspace) updateChoice() {
	origin := w.choosing
	ui.Effect(w.pickDirectory, origin)
	path, err, ready := w.pickDirectory.Take()
	if !ready {
		return
	}
	w.choosing = nil
	if origin.tabID != w.id || origin.activation != w.activation || origin.current != w.current || origin.clone != w.clone {
		return
	}
	if w.writing || errors.Is(err, app.ErrCanceled) {
		return
	}
	if d := origin.clone; d != nil {
		d.err = err
		if err == nil && path != "" {
			d.destination = path
		}
		ui.CurrentFrame().RequestRelayout()
	} else if err != nil {
		w.notice = w.errorText(err)
	} else if path != "" {
		w.open(path)
	}
}

func appColor(c gfx.Color) app.Color {
	return app.Color{Red: float64(c.Red), Green: float64(c.Green), Blue: float64(c.Blue), Alpha: float64(c.Alpha)}
}

func (w *workspace) appearance() app.Appearance {
	if w.prefs.colors().light {
		return app.AppearanceLight
	}
	return app.AppearanceDark
}

func (w *workspace) config() app.Config {
	icon, _ := kiteIcons()
	return app.Config{Title: "GitKite", Width: 1120, Height: 740, MinWidth: 540, MinHeight: 510,
		WindowControls: func() app.WindowControlsStyle {
			ink := w.theme.Foreground
			return app.WindowControlsStyle{Foreground: ink, Hover: ink.WithAlpha(0.10), Pressed: ink.WithAlpha(0.18)}
		},
		WindowBorderColor: func() app.Color {
			return appColor(w.prefs.colors().windowBorder)
		},
		OnCloseRequest: func(allow func()) {
			if !w.writing {
				allow()
			}
		},
		WindowMode: app.WindowCustomTitlebar, TitlebarHeight: titleHeight, ClearColor: appColor(w.prefs.colors().caption), Icon: icon,
		OnFileDrop: func(e gfx.FileDropEvent) gfx.EventResult {
			if w.writing || w.clone != nil || w.settingsOpen {
				return gfx.EventResult{Handled: true}
			}
			if e.Phase == gfx.FileDropDrop {
				if len(e.Paths) == 1 {
					w.open(e.Paths[0])
				} else {
					w.notice = w.tr("请拖入一个仓库文件夹。")
				}
			}
			return gfx.EventResult{Handled: true, Repaint: e.Phase == gfx.FileDropDrop}
		},
	}
}

func (w *workspace) page() ui.PageConfig {
	w.theme = w.prefs.theme()
	return ui.PageConfig{View: w.view, Theme: &w.theme, EllipsisTooltips: true, Appearance: w.appearance}
}

func (w *workspace) update() {
	// Viva cancels the previous effect and only delivers the current key.
	ui.Effect(w.load, w.current)
	commits, err, ready := w.load.Take()
	if !ready {
		return
	}
	w.loading = false
	restoring := w.restoring
	w.restoring = false
	if err != nil {
		w.offerInit = errors.Is(err, history.ErrNotRepository) && !restoring && !w.opened
		w.problem = w.errorText(err)
		if errors.Is(err, context.DeadlineExceeded) {
			w.problem = w.tr("读取超时，请检查仓库路径后重试。")
		}
		if restoring {
			message := w.tr("无法恢复上次的仓库 ") + w.tabName(w.projectTab) + w.tr("。") + w.problem
			w.closeTab(w.projectTab)
			if w.current.path != "" {
				w.restoring = w.loading && !w.opened
			}
			w.notice = message
		}
		return
	}
	w.setHistory(commits)
	if !w.opened {
		w.opened = true
		w.remember(w.current.path)
		w.saveSession()
	}
}

func (w *workspace) setHistory(commits []history.Commit) {
	had := w.projectTab.releaseHistory()
	if w.commit.empty != nil {
		w.commit.empty.release()
		w.commit.empty = nil
		had = true
	}
	if w.diff != nil {
		w.diff.release()
		w.diff = nil
		had = true
	}
	if len(commits) > 0 {
		w.history = w.historyView(commits, history.ReadDetail)
	} else {
		w.commit.empty = &historyPage{repo: w.current.path, diff: w.newDiff()}
	}
	if had {
		w.reclaimMemory()
	}
}
