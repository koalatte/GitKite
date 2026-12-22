package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type avatarProvider int

const (
	automatic avatarProvider = iota
	gravatarOnly
	githubOnly
)

type preferences struct {
	Theme                         themeID
	Light                         bool
	Scale                         int
	Spacing                       int
	Provider                      avatarProvider
	NoLookup                      bool
	NoSmooth                      bool
	ShowAuthor, ShowDate, ShowSHA bool
	ColumnDefaultsVersion         int
	FlatFiles                     bool
	DateFormat                    string
	TwelveHour, FullDate          bool
	StartHome                     bool
	Order                         history.Order
	GroupBranches, FlatRemotes    bool
	DiffMode                      diffMode
	Code                          codeSettings
	Whitespace, HideMap           bool
}

const isoDate = "2006-01-02"

func loadPreferences(file string) preferences {
	defaults := preferences{ShowAuthor: true, ShowDate: true}
	p := defaults
	if file != "" {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "settings.json"))
		if err == nil && json.Unmarshal(data, &p) != nil {
			p = defaults
		}
	}
	if !p.Theme.valid() {
		if p.Light {
			p.Theme = themePorcelain
		} else {
			p.Theme = themeFrosted
		}
	}
	p.Light = p.Theme.isLight()
	// Older versions saved all three false even when only the theme changed.
	if p.ColumnDefaultsVersion == 0 {
		if !p.ShowAuthor && !p.ShowDate && !p.ShowSHA {
			p.ShowAuthor, p.ShowDate = true, true
		}
		p.ColumnDefaultsVersion = 1
	}
	switch p.Scale {
	case 90, 100, 110, 120:
	default:
		p.Scale = 100
	}
	switch p.Spacing {
	case 0, 4, 10:
	default:
		p.Spacing = 0
	}
	switch p.DateFormat {
	case "02/01/2006", "01/02/2006", "2006/01/02":
	default:
		p.DateFormat = isoDate
	}
	if p.Provider < automatic || p.Provider > githubOnly {
		p.Provider = automatic
	}
	if p.Order != history.TopoOrder {
		p.Order = history.DateOrder
	}
	if p.DiffMode < autoDiff || p.DiffMode > unifiedDiff {
		p.DiffMode = autoDiff
	}
	p.Code = p.Code.normalized()
	return p
}

func (p preferences) lookupGitHub() bool { return p.Provider != gravatarOnly && !p.NoLookup }

func (p preferences) rowHeight() float32 { return rowHeight + float32(p.Spacing) }

func (p preferences) defaultColumns() columnSettings {
	return columnSettings{showAuthor: p.ShowAuthor, showDate: p.ShowDate, showSHA: p.ShowSHA}
}

func (p preferences) applyDefaults(tab *projectTab) {
	tab.current.order = p.Order
	tab.columns = p.defaultColumns()
	tab.flatFiles = p.FlatFiles
	tab.nav.flatRemotes = p.FlatRemotes
}

func (w *workspace) newDiff() *diffView {
	d := newDiffView()
	d.reclaim = w.reclaimMemory
	w.projectTab.diff = d
	d.mode, d.whitespace, d.hideMap = w.prefs.DiffMode, w.prefs.Whitespace, w.prefs.HideMap
	return d
}

func (w *workspace) savePreferences(next preferences) {
	if !next.Theme.valid() {
		if next.Light {
			next.Theme = themePorcelain
		} else {
			next.Theme = themeFrosted
		}
	}
	next.Light = next.Theme.isLight()
	old := w.prefs
	if next == old {
		return
	}
	ui.CurrentFrame().RequestRelayout()
	if w.recentFile != "" {
		data, err := json.Marshal(next)
		if err == nil {
			err = saveConfig(filepath.Join(filepath.Dir(w.recentFile), "settings.json"), data)
		}
		if err != nil {
			w.messages.Show(w.tr("设置保存失败"), err.Error(), ui.ToastError)
			return
		}
	}
	w.prefs = next
	w.theme = next.theme()
	if old.Provider != next.Provider || old.NoLookup != next.NoLookup {
		clear(w.avatars.remote)
	}
	for _, tab := range w.tabs {
		if tab.current.path == "" || tab.deferred {
			next.applyDefaults(tab)
			continue
		}
		if old.ShowAuthor != next.ShowAuthor {
			tab.columns.showAuthor = next.ShowAuthor
		}
		if old.ShowDate != next.ShowDate {
			tab.columns.showDate = next.ShowDate
		}
		if old.ShowSHA != next.ShowSHA {
			tab.columns.showSHA = next.ShowSHA
		}
		if tab.columns.hideMessage && tab.columns.hideGraph && tab.columns.hideRefs && !tab.columns.showAuthor && !tab.columns.showDate && !tab.columns.showSHA {
			tab.columns.hideMessage = false
		}
		if old.FlatFiles != next.FlatFiles {
			tab.flatFiles = next.FlatFiles
		}
		if old.FlatRemotes != next.FlatRemotes {
			tab.nav.flatRemotes = next.FlatRemotes
			if tab.nav.ready {
				tab.nav.filter()
			}
		}
		if old.Scale != next.Scale {
			for i := range tab.nav.groups {
				tab.nav.groups[i].width = 0
			}
		}
		if d := tab.diff; d != nil {
			if old.DiffMode != next.DiffMode {
				d.mode = next.DiffMode
			}
			if old.Whitespace != next.Whitespace {
				d.whitespace = next.Whitespace
			}
			if old.HideMap != next.HideMap {
				d.hideMap = next.HideMap
			}
		}
	}
}

func (w *workspace) formatDate(value, today string) string {
	date, clock, ok := strings.Cut(value, " ")
	if !ok {
		return value
	}
	if w.prefs.TwelveHour {
		t, err := time.Parse("15:04", clock)
		if err != nil {
			return value
		}
		clock = t.Format("3:04 PM")
	}
	if today != "" && today == date && !w.prefs.FullDate {
		return w.tr("今天  ") + clock
	}
	if format := w.prefs.DateFormat; format != "" && format != isoDate {
		t, err := time.Parse(isoDate, date)
		if err != nil {
			return value
		}
		date = t.Format(format)
	}
	return date + " " + clock
}
