package workbench

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestIconOverheadMeasure(t *testing.T) {
	icons := []struct {
		name string
		icon gfx.Icon
	}{
		{"gear", gearIcon},
		{"clock", clockIcon},
		{"palette", paletteIcon},
		{"paragraph", paragraphIcon},
		{"expandAll", expandAllIcon},
		{"collapseAll", collapseAllIcon},
		{"document", documentIcon},
		{"backToTop", backToTopIcon},
		{"list", listIcon},
		{"tree", treeIcon},
		{"plus", plusIcon},
		{"left", leftIcon},
		{"right", rightIcon},
		{"down", downIcon},
		{"up", upIcon},
		{"next", nextIcon},
		{"back", backIcon},
		{"close", closeIcon},
		{"home", homeIcon},
		{"open", openIcon},
		{"copy", copyIcon},
		{"branch", branchIcon},
		{"tag", tagIcon},
		{"remote", remoteIcon},
		{"search", searchIcon},
		{"refresh", refreshIcon},
		{"locate", locateIcon},
		{"settings", settingsIcon},
		{"undo", undoIcon},
		{"redo", redoIcon},
		{"pull", pullIcon},
		{"push", pushIcon},
		{"commit", commitIcon},
		{"statusA", fileIcons["A"].icon},
		{"statusD", fileIcons["D"].icon},
		{"statusM", fileIcons["M"].icon},
		{"statusR", fileIcons["R"].icon},
	}

	measure := func(label string, transform func(gfx.Icon, float32, gfx.Color) gfx.Icon) {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		c := new(gfx.Canvas)
		c.Reset()
		totalTris := 0
		var worst string
		worstTris := 0
		colors := []gfx.Color{darkColors.ink, darkColors.secondary, darkColors.subtle, darkColors.blue, darkColors.mint}
		for i, item := range icons {
			start := len(c.Triangles())
			size := float32(16)
			if i%3 == 0 {
				size = 13
			} else if i%3 == 1 {
				size = 15
			}
			// 模拟不同 clip/颜色下重复绘制
			for j, col := range colors {
				ic := transform(item.icon, size, col)
				c.Clip(gfx.Rect{X: float32(j * 20), Y: float32(i * 20), Width: size, Height: size})
				c.DrawIcon(ic, gfx.Rect{X: float32(j * 20), Y: float32(i * 20), Width: size, Height: size}, col)
				c.Unclip()
			}
			dt := len(c.Triangles()) - start
			totalTris += dt
			if dt > worstTris {
				worstTris = dt
				worst = fmt.Sprintf("%s(%d)", item.name, dt/len(colors))
			}
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		heapDiff := float64(int64(after.HeapAlloc)-int64(before.HeapAlloc)) / (1024 * 1024)
		t.Logf("%-28s tris=%6d worst=%-20s heap=%.2f MiB (delta=%+.2f MiB)",
			label, totalTris, worst, float64(after.HeapAlloc)/(1024*1024), heapDiff)
		runtime.KeepAlive(c)
	}

	measure("vector CapRound/JoinRound", func(ic gfx.Icon, _ float32, _ gfx.Color) gfx.Icon { return ic })
	measure("vector CapButt/JoinMiter", func(ic gfx.Icon, _ float32, _ gfx.Color) gfx.Icon {
		ic.Cap = gfx.CapButt
		ic.Join = gfx.JoinMiter
		return ic
	})
	iconCache.reset()
	measure("bitmap cache @1.1x", func(ic gfx.Icon, size float32, col gfx.Color) gfx.Icon {
		return iconCache.get(ic, size, col, 1.1, themeFrosted)
	})
	n, bytes := iconCache.stats()
	t.Logf("bitmap cache stats @1.1x: entries=%d bytes=%.1f KiB", n, float64(bytes)/1024)
	// 切换主题（含同极性暗色/浅色切换）或缩放应释放旧缓存
	_ = iconCache.get(branchIcon, 16, sculpturalColors.ink, 1.1, themeSculptural)
	n1, _ := iconCache.stats()
	if n1 != 1 {
		t.Fatalf("same-polarity theme switch did not release old icon cache: entries=%d", n1)
	}
	_ = iconCache.get(branchIcon, 16, lightColors.ink, 1.1, themePorcelain)
	n2, _ := iconCache.stats()
	if n2 != 1 {
		t.Fatalf("theme switch did not release old icon cache: entries=%d", n2)
	}
	_ = iconCache.get(branchIcon, 16, lightColors.ink, 2.0, themePorcelain)
	n3, _ := iconCache.stats()
	if n3 != 1 {
		t.Fatalf("scale switch did not release old icon cache: entries=%d", n3)
	}
	iconCache.reset()
}
