package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync"
)

var (
	trayLightOnce sync.Once
	trayLightPNG  []byte
	trayDarkOnce  sync.Once
	trayDarkPNG   []byte
)

// generateTrayIconPNG returns a cached 32x32 PNG tray icon encoded lazily via sync.Once
// so boot and appearance transitions never re-encode pixels repeatedly.
func generateTrayIconPNG(darkTaskbar bool) []byte {
	if darkTaskbar {
		trayDarkOnce.Do(func() {
			trayDarkPNG = encodeTrayIconPNG(true)
		})
		return trayDarkPNG
	}
	trayLightOnce.Do(func() {
		trayLightPNG = encodeTrayIconPNG(false)
	})
	return trayLightPNG
}

func encodeTrayIconPNG(darkTaskbar bool) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	bg := color.NRGBA{R: 17, G: 24, B: 39, A: 255}
	fg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	accent := color.NRGBA{R: 194, G: 65, B: 12, A: 255}
	if darkTaskbar {
		bg = color.NRGBA{R: 242, G: 244, B: 248, A: 255}
		fg = color.NRGBA{R: 17, G: 24, B: 39, A: 255}
		accent = color.NRGBA{R: 249, G: 115, B: 22, A: 255}
	}

	// Rounded square background (margin 2, radius 7).
	for y := 2; y < size-2; y++ {
		for x := 2; x < size-2; x++ {
			if insideRoundedRect(x, y, 2, 2, size-4, size-4, 7) {
				img.SetNRGBA(x, y, bg)
			}
		}
	}

	// Minimal 2x2 calendar/schedule grid glyph.
	fillRect(img, 8, 9, 16, 3, fg)      // header bar
	fillRect(img, 8, 15, 7, 4, fg)      // top-left cell
	fillRect(img, 17, 15, 7, 4, accent) // top-right urgent dot cell
	fillRect(img, 8, 21, 7, 4, fg)      // bottom-left cell
	fillRect(img, 17, 21, 7, 4, fg)     // bottom-right cell

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func insideRoundedRect(px, py, x, y, w, h, r int) bool {
	if px < x || py < y || px >= x+w || py >= y+h {
		return false
	}
	cx := px
	if px < x+r {
		cx = x + r
	} else if px >= x+w-r {
		cx = x + w - r - 1
	}
	cy := py
	if py < y+r {
		cy = y + r
	} else if py >= y+h-r {
		cy = y + h - r - 1
	}
	dx := px - cx
	dy := py - cy
	return dx*dx+dy*dy <= r*r
}

func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			img.SetNRGBA(xx, yy, c)
		}
	}
}
