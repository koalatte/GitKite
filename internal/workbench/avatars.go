package workbench

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Local overrides and downloaded avatars have separate lifetimes.
type avatarBook struct {
	dir    string
	images map[string]gfx.Bitmap
	online bool
	remote map[string]*remoteAvatar
	client avatarClient
}

func (a *avatarBook) path(email string) string {
	return filepath.Join(a.dir, fmt.Sprintf("%x.png", sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))))
}

func (a *avatarBook) load() {
	a.images = make(map[string]gfx.Bitmap)
	if a.dir == "" {
		return
	}
	entries, _ := os.ReadDir(a.dir)
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".png") {
			continue
		}
		name := filepath.Join(a.dir, e.Name())
		if img, err := readPhoto(name); err == nil {
			a.images[name] = bitmap(img)
		}
	}
}

func readPhoto(name string) (*image.RGBA, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return decodePhoto(f)
}

func decodePhoto(f io.Reader) (*image.RGBA, error) {
	const limit = 10 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || len(data) > limit || cfg.Width > 4096 || cfg.Height > 4096 || min(cfg.Width, cfg.Height) < 1 {
		return nil, errors.New("请选择 10 MiB、4096 × 4096 以内的 PNG 或 JPEG 图片")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	const size = 80
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	side := min(cfg.Width, cfg.Height)
	for y := range size {
		for x := range size {
			out.Set(x, y, src.At((cfg.Width-side)/2+x*side/size, (cfg.Height-side)/2+y*side/size))
		}
	}
	return out, nil
}

func bitmap(img *image.RGBA) gfx.Bitmap {
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
	}
	sum := sha256.Sum256(pix)
	return gfx.Bitmap{Width: img.Rect.Dx(), Height: img.Rect.Dy(), Stride: img.Stride, Pix: pix, ID: binary.LittleEndian.Uint64(sum[:8])}
}

func (a *avatarBook) set(email, source string) error {
	name := a.path(email)
	if source == "" {
		if a.dir != "" {
			if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		delete(a.images, name)
		return nil
	}
	img, err := readPhoto(source)
	if err != nil {
		return err
	}
	if a.dir != "" {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		if err := saveConfig(name, buf.Bytes()); err != nil {
			return err
		}
	}
	a.images[name] = bitmap(img)
	return nil
}

func (w *workspace) avatarMenu(m *ui.MenuItems, email string) {
	if email == "" {
		return
	}
	m.Separator()
	source := ""
	if m.Item(w.tr("设置作者头像")).Clicked() {
		files, err := app.OpenFiles(app.OpenFileOptions{Title: w.tr("选择作者头像"), Filters: []app.FileFilter{{Name: "PNG / JPEG", Pattern: "*.png;*.jpg;*.jpeg"}}})
		if err != nil || len(files) == 0 {
			if err != nil && !errors.Is(err, app.ErrCanceled) {
				w.messages.Show(w.tr("无法选择头像"), w.errorText(err), ui.ToastError)
			}
			return
		}
		source = files[0]
	} else if w.avatars.images[w.avatars.path(email)].Width == 0 || !m.Item(w.tr("移除作者头像")).Clicked() {
		return
	}
	if err := w.avatars.set(email, source); err != nil {
		w.messages.Show(w.tr("无法更新头像"), w.errorText(err), ui.ToastError)
	}
}

func drawPhoto(d *ui.DrawContext, photo gfx.Bitmap, box gfx.Rect) {
	d.Canvas.DrawBitmapShaded(photo, gfx.Rect{Width: float32(photo.Width), Height: float32(photo.Height)}, box, box.Width/2, 0)
}
