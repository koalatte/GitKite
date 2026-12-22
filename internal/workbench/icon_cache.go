package workbench

import (
	"hash/fnv"
	"math"
	"sync"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	maxIconCacheEntries = 256
	maxIconCacheBytes   = 1 << 20
)

type iconBitmapKey struct {
	commands *gfx.PathCommand
	count    int
	viewBox  float32
	stroke   float32
	cap      gfx.StrokeCap
	px       int
	r, g, b  uint8
	a        uint8
}

type iconBitmapEntry struct {
	bitmap gfx.Bitmap
	icon   gfx.Icon
	bytes  int
}

type iconBitmapCache struct {
	mu       sync.Mutex
	scalePct int
	light    bool
	bytes    int
	entries  map[iconBitmapKey]*iconBitmapEntry
}

var iconCache iconBitmapCache

func (c *iconBitmapCache) clearLocked() {
	clear(c.entries)
	c.entries = nil
	c.bytes = 0
}

func (c *iconBitmapCache) reset() {
	c.mu.Lock()
	c.clearLocked()
	c.mu.Unlock()
}

func (c *iconBitmapCache) stats() (entries, bytes int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries), c.bytes
}

func (c *iconBitmapCache) get(icon gfx.Icon, size float32, color gfx.Color, scale float32, light bool) gfx.Icon {
	if icon.Bitmap != nil || len(icon.Layers) > 0 || len(icon.Commands) == 0 || icon.ViewBox <= 0 || icon.ViewHeight > 0 || size <= 0 {
		return icon
	}
	if scale < 1 {
		scale = 1
	}
	px := max(1, int(math.Round(float64(size*scale))))
	// 过大图标直接走矢量路径，避免位图占用过高内存
	if px > 64 {
		return icon
	}
	scalePct := int(math.Round(float64(scale * 100)))
	key := iconBitmapKey{
		commands: &icon.Commands[0],
		count:    len(icon.Commands),
		viewBox:  icon.ViewBox,
		stroke:   icon.Stroke,
		cap:      icon.Cap,
		px:       px,
		r:        clampByte(color.Red),
		g:        clampByte(color.Green),
		b:        clampByte(color.Blue),
		a:        clampByte(color.Alpha),
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.scalePct != scalePct || c.light != light {
		c.clearLocked()
		c.scalePct = scalePct
		c.light = light
	}
	if entry, ok := c.entries[key]; ok {
		return entry.icon
	}
	bmp := rasterizeIcon(icon, px, key.r, key.g, key.b, key.a, iconBitmapID(key, icon.Commands))
	sizeBytes := len(bmp.Pix)
	if c.entries == nil {
		c.entries = make(map[iconBitmapKey]*iconBitmapEntry, 64)
	}
	if len(c.entries) >= maxIconCacheEntries || c.bytes+sizeBytes > maxIconCacheBytes {
		c.clearLocked()
		c.entries = make(map[iconBitmapKey]*iconBitmapEntry, 64)
	}
	entry := &iconBitmapEntry{bitmap: bmp, bytes: sizeBytes}
	entry.icon = gfx.Icon{ViewBox: icon.ViewBox, Bitmap: &entry.bitmap}
	c.entries[key] = entry
	c.bytes += sizeBytes
	return entry.icon
}

func currentIconScale() float32 {
	if c := ui.Canvas(); c != nil {
		return max(1, c.PixelScale())
	}
	return 1
}

func cachedIcon(icon gfx.Icon, size float32, color gfx.Color) gfx.Icon {
	return iconCache.get(icon, size, color, currentIconScale(), paintColors() == &lightColors)
}

func uiIcon(icon gfx.Icon, size float32, color gfx.Color) ui.Box {
	return ui.Icon(cachedIcon(icon, size, color)).Size(size, size).Color(color)
}

func clampByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(float64(v * 255)))
}

func iconBitmapID(key iconBitmapKey, cmds []gfx.PathCommand) uint64 {
	h := fnv.New64a()
	var buf [17]byte
	// 使用命令内容摘要和样式参数生成稳定的非零纹理 ID
	buf[0] = byte(key.count)
	buf[1] = byte(key.count >> 8)
	buf[2] = byte(key.px)
	buf[3] = byte(key.px >> 8)
	buf[4] = key.r
	buf[5] = key.g
	buf[6] = key.b
	buf[7] = key.a
	buf[8] = byte(key.cap)
	vb := math.Float32bits(key.viewBox)
	st := math.Float32bits(key.stroke)
	buf[9], buf[10], buf[11], buf[12] = byte(vb), byte(vb>>8), byte(vb>>16), byte(vb>>24)
	buf[13], buf[14], buf[15], buf[16] = byte(st), byte(st>>8), byte(st>>16), byte(st>>24)
	_, _ = h.Write(buf[:])
	for _, cmd := range cmds {
		var cb [25]byte
		cb[0] = byte(cmd.Kind)
		putF32 := func(off int, v float32) {
			u := math.Float32bits(v)
			cb[off], cb[off+1], cb[off+2], cb[off+3] = byte(u), byte(u>>8), byte(u>>16), byte(u>>24)
		}
		putF32(1, cmd.Point.X)
		putF32(5, cmd.Point.Y)
		putF32(9, cmd.Control1.X)
		putF32(13, cmd.Control1.Y)
		putF32(17, cmd.Control2.X)
		putF32(21, cmd.Control2.Y)
		_, _ = h.Write(cb[:])
	}
	id := h.Sum64()
	if id == 0 {
		id = 1
	}
	return id
}

type iconSeg struct {
	x0, y0, x1, y1 float32
}

func flattenIcon(commands []gfx.PathCommand, scale float32) []iconSeg {
	var segs []iconSeg
	var cur, start gfx.Point
	hasStart := false
	addLine := func(to gfx.Point) {
		segs = append(segs, iconSeg{cur.X, cur.Y, to.X, to.Y})
		cur = to
	}
	for _, cmd := range commands {
		switch cmd.Kind {
		case gfx.PathCommandMove:
			cur = gfx.Point{X: cmd.Point.X * scale, Y: cmd.Point.Y * scale}
			start = cur
			hasStart = true
		case gfx.PathCommandLine:
			to := gfx.Point{X: cmd.Point.X * scale, Y: cmd.Point.Y * scale}
			addLine(to)
		case gfx.PathCommandQuad:
			c1 := gfx.Point{X: cmd.Control1.X * scale, Y: cmd.Control1.Y * scale}
			to := gfx.Point{X: cmd.Point.X * scale, Y: cmd.Point.Y * scale}
			p0 := cur
			const steps = 10
			for i := 1; i <= steps; i++ {
				t := float32(i) / steps
				mt := 1 - t
				pt := gfx.Point{
					X: mt*mt*p0.X + 2*mt*t*c1.X + t*t*to.X,
					Y: mt*mt*p0.Y + 2*mt*t*c1.Y + t*t*to.Y,
				}
				addLine(pt)
			}
		case gfx.PathCommandCubic:
			c1 := gfx.Point{X: cmd.Control1.X * scale, Y: cmd.Control1.Y * scale}
			c2 := gfx.Point{X: cmd.Control2.X * scale, Y: cmd.Control2.Y * scale}
			to := gfx.Point{X: cmd.Point.X * scale, Y: cmd.Point.Y * scale}
			p0 := cur
			const steps = 14
			for i := 1; i <= steps; i++ {
				t := float32(i) / steps
				mt := 1 - t
				mt2, t2 := mt*mt, t*t
				pt := gfx.Point{
					X: mt2*mt*p0.X + 3*mt2*t*c1.X + 3*mt*t2*c2.X + t2*t*to.X,
					Y: mt2*mt*p0.Y + 3*mt2*t*c1.Y + 3*mt*t2*c2.Y + t2*t*to.Y,
				}
				addLine(pt)
			}
		case gfx.PathCommandClose:
			if hasStart {
				addLine(start)
			}
		}
	}
	return segs
}

func distToSeg(px, py float32, s iconSeg) float32 {
	dx, dy := s.x1-s.x0, s.y1-s.y0
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		ex, ey := px-s.x0, py-s.y0
		return float32(math.Sqrt(float64(ex*ex + ey*ey)))
	}
	t := ((px-s.x0)*dx + (py-s.y0)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	cx, cy := s.x0+t*dx, s.y0+t*dy
	ex, ey := px-cx, py-cy
	return float32(math.Sqrt(float64(ex*ex + ey*ey)))
}

func pointInSegments(px, py float32, segs []iconSeg) bool {
	winding := 0
	for _, s := range segs {
		if s.y0 <= py {
			if s.y1 > py && (s.x1-s.x0)*(py-s.y0)-(px-s.x0)*(s.y1-s.y0) > 0 {
				winding++
			}
		} else if s.y1 <= py && (s.x1-s.x0)*(py-s.y0)-(px-s.x0)*(s.y1-s.y0) < 0 {
			winding--
		}
	}
	return winding != 0
}

func rasterizeIcon(icon gfx.Icon, px int, r, g, b, a uint8, id uint64) gfx.Bitmap {
	scale := float32(px) / icon.ViewBox
	segs := flattenIcon(icon.Commands, scale)
	pix := make([]byte, px*px*4)
	halfStroke := icon.Stroke * scale * 0.5
	const ss = 3
	const invSamples = 1.0 / float32(ss*ss)
	for y := range px {
		for x := range px {
			var cov float32
			if halfStroke > 0 {
				for sy := range ss {
					fy := float32(y) + (float32(sy)+0.5)/ss
					for sx := range ss {
						fx := float32(x) + (float32(sx)+0.5)/ss
						best := float32(1e9)
						for _, s := range segs {
							if d := distToSeg(fx, fy, s); d < best {
								best = d
							}
						}
						if best <= halfStroke {
							cov += 1
						}
					}
				}
				cov *= invSamples
			} else {
				for sy := range ss {
					fy := float32(y) + (float32(sy)+0.5)/ss
					for sx := range ss {
						fx := float32(x) + (float32(sx)+0.5)/ss
						if pointInSegments(fx, fy, segs) {
							cov += 1
						}
					}
				}
				cov *= invSamples
			}
			if cov <= 0 {
				continue
			}
			alpha := (float32(a) / 255.0) * cov
			outA := clampByte(alpha)
			outR := clampByte((float32(r) / 255.0) * alpha)
			outG := clampByte((float32(g) / 255.0) * alpha)
			outB := clampByte((float32(b) / 255.0) * alpha)
			idx := (y*px + x) * 4
			// Viva Canvas 使用预乘 BGRA
			pix[idx] = outB
			pix[idx+1] = outG
			pix[idx+2] = outR
			pix[idx+3] = outA
		}
	}
	return gfx.Bitmap{Width: px, Height: px, Stride: px * 4, Pix: pix, ID: id}
}
