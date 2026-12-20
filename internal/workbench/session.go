package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	recentSaveError  = "无法保存最近打开的仓库。"
	sessionSaveError = "无法保存标签页会话。"
)

type tabSession struct {
	Tabs   []string `json:"tabs"`
	Active int      `json:"active"`
}

func (w *workspace) sessionFile() string {
	if w.recentFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(w.recentFile), "session.json")
}

func containsPath(paths []string, target string) bool {
	return slices.ContainsFunc(paths, func(p string) bool {
		return samePath(p, target)
	})
}

func (tab *projectTab) inSession() bool {
	return tab.current.path != "" && (tab.opened || tab.fromSession)
}

func (w *workspace) restoreSession() bool {
	file := w.sessionFile()
	if file == "" {
		return false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	var stored tabSession
	if json.Unmarshal(data, &stored) != nil {
		return false
	}
	if len(stored.Tabs) == 0 {
		return true
	}
	paths := make([]string, 0, len(stored.Tabs))
	active := 0
	for i, raw := range stored.Tabs {
		if !filepath.IsAbs(raw) {
			continue
		}
		abs := filepath.Clean(raw)
		pos := slices.IndexFunc(paths, func(p string) bool {
			return samePath(p, abs)
		})
		if pos < 0 {
			pos = len(paths)
			paths = append(paths, abs)
		}
		if i == stored.Active {
			active = pos
		}
	}
	if len(paths) == 0 {
		return false
	}
	w.tabs = make([]*projectTab, 0, len(paths))
	for _, p := range paths {
		tab := w.createTab()
		tab.current.path = p
		tab.fromSession = true
		tab.deferred = true
		w.tabs = append(w.tabs, tab)
	}
	w.projectTab = w.tabs[active]
	w.projectTab.activation++
	w.projectTab.deferred = false
	w.reload("")
	w.restoring = w.loading
	return true
}

func (w *workspace) saveSession() {
	file := w.sessionFile()
	if file == "" {
		return
	}
	tabs := make([]string, 0, len(w.tabs))
	active := -1
	for _, tab := range w.tabs {
		if !tab.inSession() {
			continue
		}
		if tab == w.projectTab {
			active = len(tabs)
		}
		tabs = append(tabs, tab.current.path)
	}
	if active < 0 {
		active = 0
		for _, recent := range w.recent {
			if pos := slices.IndexFunc(tabs, func(p string) bool { return samePath(p, recent) }); pos >= 0 {
				active = pos
				break
			}
		}
	}
	data, err := json.Marshal(tabSession{Tabs: tabs, Active: active})
	if err == nil {
		err = saveConfig(file, data)
	}
	if err != nil {
		w.notice = w.tr(sessionSaveError) + err.Error()
		return
	}
	if strings.HasPrefix(w.notice, w.tr(sessionSaveError)) {
		w.notice = ""
	}
}
