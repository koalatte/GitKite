package workbench

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type avatarBook struct {
	dir    string
	online bool
	remote map[string]*remoteAvatar
	client avatarClient
}

func decodePhoto(f io.Reader) (*image.RGBA, error) {
	const limit = 10 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || len(data) > limit || cfg.Width > 4096 || cfg.Height > 4096 || min(cfg.Width, cfg.Height) < 1 {
		return nil, errors.New("invalid or oversized avatar image")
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

func drawPhoto(d *ui.DrawContext, photo gfx.Bitmap, box gfx.Rect) {
	d.Canvas.DrawBitmapShaded(photo, gfx.Rect{Width: float32(photo.Width), Height: float32(photo.Height)}, box, box.Width/2, 0)
}
