package workbench

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"gitkite/internal/history"
)

func TestSettingsPages(t *testing.T) {
	file := filepath.Join(t.TempDir(), "recent.json")
	w := newWorkspace("", "dev", file)
	w.current.path = "sample"
	rows := []history.Commit{{ID: "aaaaaaaa", Subject: "first"}, {ID: "bbbbbbbb", Subject: "second", Date: "2024-01-23 15:16"}}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	click := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			clickLabel(t, s, label)
		}
	}
	click("second", "设置", "主题", "雪瓷朱砂（浅色）", "列表间距", "宽松", "文字缩放", "110%", "头像来源", "Gravatar")
	if !w.prefs.Light || w.prefs.Theme != themePorcelain || w.theme.Background != lightColors.canvasBG || w.prefs.Scale != 110 || w.prefs.Provider != gravatarOnly || w.prefs.rowHeight() != 38 {
		t.Fatalf("appearance: %+v", w.prefs)
	}
	click("布局", "显示时间列", "显示作者列")
	saved := loadPreferences(file)
	if w.columns.showAuthor || w.columns.showDate || saved.ShowAuthor || saved.ShowDate {
		t.Fatal("explicitly hidden columns must stay hidden")
	}
	click("显示时间列", "显示作者列", "平滑滚动", "变更文件视图", "平铺")
	click("日期与时间", "日期格式", "DD/MM/YYYY", "时间格式", "12 小时制")
	waitLabel(t, s, "20/12/2026 3:04 PM")
	click("环境", "启动时", "显示主页", "默认历史顺序", "拓扑优先")
	click("分支管理", "合并显示本地和远端分支", "远端分支列表", "平铺")
	click("头像请求", "通过 GitHub 提交匹配作者")
	click("差异查看器", "对比布局", "单栏对比", "显示空白字符", "显示缩略图")
	click("快捷栏", "自定义快捷栏", "下移 后退", "保存", "完成")
	waitLabel(t, s, "23/01/2024 3:16 PM")
	selected, err := s.Locate("second")
	if err != nil || selected.Bounds.Height != 38 || w.current.order != history.DateOrder || !w.flatFiles || !w.columns.showAuthor || !w.columns.showDate || !w.prefs.NoSmooth || !w.nav.flatRemotes || !w.prefs.NoLookup || !w.prefs.GroupBranches || !w.diff.hideMap || !w.diff.whitespace || w.diff.mode != unifiedDiff {
		t.Fatalf("applied: %v %v %+v", selected, err, w.prefs)
	}
	if err := os.WriteFile(file, []byte("[\""+filepath.ToSlash(t.TempDir())+"\"]"), 0600); err != nil {
		t.Fatal(err)
	}
	restored := newWorkspace("", "dev", file)
	if restored.prefs != w.prefs || restored.current.path != "" || restored.current.order != history.TopoOrder || !restored.columns.showDate || !restored.flatFiles || restored.quick.items[0].Name != "Redo" {
		t.Fatalf("restored: %+v", restored.prefs)
	}
	click("设置", "主题")
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if !w.settingsOpen {
		t.Fatal("closing the dropdown closed settings")
	}
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "提交详情")
}

func TestHistoryColumnDefaults(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		settings     string
		author, date bool
	}{
		{`{"Light":true}`, true, true},
		{`{"ShowAuthor":false,"ShowDate":false,"ShowSHA":false}`, true, true},
		{`{"ShowAuthor":false,"ShowDate":true}`, false, true},
		{`{"ShowDate":false}`, true, false},
		{`{"ShowAuthor":false,"ShowDate":false,"ShowSHA":true}`, false, false},
	} {
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(tc.settings), 0600); err != nil {
			t.Fatal(err)
		}
		w := newWorkspace("", "test", filepath.Join(dir, "recent.json"))
		if w.columns.showAuthor != tc.author || w.columns.showDate != tc.date {
			t.Errorf("%s: columns %+v", tc.settings, w.columns)
		}
	}
}

func TestPreferenceSaveFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	file := filepath.Join(filepath.Dir(path), "recent.json")
	if err := os.WriteFile(path, []byte(`{"Scale":560,"Provider":-1,"Spacing":-40,"DateFormat":"bad"}`), 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "dev", file)
	if w.prefs != loadPreferences("") {
		t.Fatalf("invalid settings: %+v", w.prefs)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	s := openSession(t, w)
	clickLabel(t, s, "设置")
	clickLabel(t, s, "主题")
	clickLabel(t, s, "雪瓷朱砂（浅色）")
	waitLabel(t, s, "设置保存失败")
	if w.prefs.Light || w.prefs.Theme != themeFrosted || w.theme.Background != darkColors.canvasBG {
		t.Fatal("failed theme applied")
	}
}

func TestGroupedBranchBadge(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "base")
	git("remote", "add", "upstream", filepath.Join(t.TempDir(), "bare"))
	git("update-ref", "refs/remotes/upstream/trunk", "HEAD")
	git("branch", "--set-upstream-to=upstream/trunk")
	refs, err := history.ReadReferences(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", "")
	w.nav.setData(navigationData{refs: refs})
	rows, err := history.Read(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if b := w.badge(rows[0].Refs); b.grouped || b.more != "+1" {
		t.Fatalf("default: %+v", b)
	}
	w.prefs.GroupBranches = true
	if b := w.badge(rows[0].Refs); !b.grouped || b.more != "" || !b.head {
		t.Fatalf("grouped: %+v %q", b, rows[0].Refs)
	}
	if b := w.badge(rows[0].Refs + ", tag: release"); b.more != "+1" {
		t.Fatal(b)
	}
	git("commit", "--allow-empty", "-m", "local")
	rows, err = history.Read(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if w.badge(row.Refs).grouped {
			t.Fatalf("diverged refs: %s", row.Refs)
		}
	}
}

func TestAvatarProviderIsolation(t *testing.T) {
	var hosts []string
	a := avatarBook{}
	a.initOnline()
	a.client.http.Transport = avatarTransport(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Host)
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	for _, tc := range []struct {
		provider    avatarProvider
		email, host string
	}{
		{gravatarOnly, "a@users.noreply.github.com", "www.gravatar.com"},
		{githubOnly, "a@users.noreply.github.com", "avatars.githubusercontent.com"},
		{githubOnly, "a@example.com", "api.github.com"},
	} {
		hosts = nil
		author := avatarRequest{provider: tc.provider, email: tc.email, project: "org/repo", commit: "abc"}
		if tc.email != "a@example.com" {
			author.commit = ""
		}
		_, _ = a.client.fetch(t.Context(), author)
		if !slices.Equal(hosts, []string{tc.host}) {
			t.Fatalf("%+v got %v", tc, hosts)
		}
	}
}

func TestLightModeColors(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.prefs.Light = true
	w.history = w.historyView([]history.Commit{
		{ID: "head", Subject: "light head", Author: "Wu", Parents: []string{"base"}},
		{ID: "merge", Subject: "light merge", Author: "Wu", Parents: []string{"base", "topic"}},
		{ID: "base", Subject: "light base", Author: "Wu"},
	}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{Files: []history.Change{{Path: "dir/file.go", Status: "M"}}}, nil
	})
	s := openSession(t, w)
	waitLabel(t, s, "dir")
	cfg := w.config()
	if w.appearance() != app.AppearanceLight {
		t.Fatalf("light appearance: %v", w.appearance())
	}
	if cfg.ClearColor != appColor(lightColors.caption) {
		t.Fatalf("light clear color: %+v", cfg.ClearColor)
	}
	if got := cfg.WindowBorderColor(); got != appColor(lightColors.windowBorder) {
		t.Fatalf("light border color: %+v", got)
	}
	if tip := w.theme.Tooltip; tip.Background != lightColors.canvasBG || tip.Text != lightColors.ink || tip.Border != lightColors.rule || tip.BorderSize != 1 {
		t.Fatalf("light tooltip: %+v", tip)
	}
	accent := gfx.RGB24(lightPalette[0])
	wantRing := accent.Mix(lightColors.ink, 0.42)
	var foundRing, foundDot, foundShadow bool
	for _, p := range s.Snapshot().Primitives {
		if p.Color == wantRing && p.Radius == 13 {
			foundRing = true
		}
		if p.Color == accent && p.Radius == 11 {
			foundDot = true
		}
		if p.Color == darkColors.bandShadow {
			foundShadow = true
		}
	}
	if !foundDot || !foundRing || foundShadow {
		t.Fatalf("light graph: dot=%t ring=%t darkShadow=%t", foundDot, foundRing, foundShadow)
	}
	if lightColors.bandShadow.Alpha >= 0.1 || lightColors.folderFill == darkColors.folderFill || lightColors.folderStroke == darkColors.folderStroke {
		t.Fatal("light palette tokens still match dark colors")
	}
	w.prefs.Light = false
	w.prefs.Theme = themeFrosted
	if w.appearance() != app.AppearanceDark || cfg.WindowBorderColor() != appColor(darkColors.windowBorder) {
		t.Fatal("dark appearance or border did not follow preference")
	}
}

func TestFourBuiltInThemes(t *testing.T) {
	seenBG := make(map[gfx.Color]themeID, len(allThemes))
	for _, id := range allThemes {
		c := colorsForTheme(id)
		if c.id != id {
			t.Fatalf("theme %q mapped to %q", id, c.id)
		}
		if prev, dup := seenBG[c.canvasBG]; dup {
			t.Fatalf("themes %q and %q share canvasBG %+v", prev, id, c.canvasBG)
		}
		seenBG[c.canvasBG] = id
	}

	// 旧配置仅包含 Light 布尔值时应平滑迁移至默认浅色/深色主题
	dir := t.TempDir()
	recent := filepath.Join(dir, "recent.json")
	for _, tc := range []struct {
		raw       string
		wantTheme themeID
		wantLight bool
	}{
		{`{"Light":true}`, themePorcelain, true},
		{`{"Light":false}`, themeFrosted, false},
		{`{"Theme":"paper"}`, themePaper, true},
		{`{"Theme":"sculptural"}`, themeSculptural, false},
		{`{"Theme":"unknown","Light":true}`, themePorcelain, true},
	} {
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		got := loadPreferences(recent)
		if got.Theme != tc.wantTheme || got.Light != tc.wantLight {
			t.Fatalf("%s: got Theme=%q Light=%t, want Theme=%q Light=%t", tc.raw, got.Theme, got.Light, tc.wantTheme, tc.wantLight)
		}
	}

	// 逐一切换四套主题并验证表面色、极性、语法高亮和窗口边框色联动
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.history = w.historyView([]history.Commit{{ID: "head", Subject: "theme check", Author: "Lin"}}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	clickLabel(t, s, "设置")
	for _, tc := range []struct {
		id         themeID
		wantApp    app.Appearance
		wantColors *colors
	}{
		{themeSculptural, app.AppearanceDark, &sculpturalColors},
		{themePorcelain, app.AppearanceLight, &porcelainColors},
		{themePaper, app.AppearanceLight, &paperColors},
		{themeFrosted, app.AppearanceDark, &frostedColors},
	} {
		clickLabel(t, s, "主题")
		clickLabel(t, s, tc.id.label())
		if w.prefs.Theme != tc.id || w.appearance() != tc.wantApp || w.theme.Background != tc.wantColors.canvasBG || w.theme.Primary != tc.wantColors.primaryBG {
			t.Fatalf("theme %q not applied: prefs=%+v bg=%+v primary=%+v", tc.id, w.prefs, w.theme.Background, w.theme.Primary)
		}
		if syntaxColors(w.prefs.colors()) != tc.wantColors.syntax {
			t.Fatalf("theme %q syntax mismatch", tc.id)
		}
	}
}
