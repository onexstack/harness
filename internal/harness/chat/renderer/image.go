// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package renderer

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

// Image size caps: a rendered image is scaled to fit within these cell
// dimensions so a single image never dominates the chat pane.
const (
	maxImageCellW = 60
	maxImageCellH = 30
)

// ImageBackend renders a decoded image into terminal display lines. Each
// returned string is one visual row, so the result slots directly into the
// message view's line model.
type ImageBackend interface {
	// Render scales the image to fit a width of cellW columns and returns the
	// display lines. The number of lines depends on the image aspect ratio and
	// the backend's vertical resolution.
	Render(img image.Image, cellW int) []string
}

// HalfBlockBackend renders images as true-colour upper-half-block characters
// (U+2580 ▀) — two vertical pixels per row — the same technique used by devzat.
// It works on any true-colour terminal and needs no special terminal protocol.
type HalfBlockBackend struct{}

// NewHalfBlockBackend returns a half-block ANSI image backend.
func NewHalfBlockBackend() ImageBackend { return HalfBlockBackend{} }

// Render implements ImageBackend.
func (HalfBlockBackend) Render(img image.Image, cellW int) []string {
	if cellW > maxImageCellW {
		cellW = maxImageCellW
	}
	if cellW < 1 {
		cellW = 1
	}
	src := img.Bounds()
	srcW, srcH := src.Dx(), src.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil
	}

	// One character covers two vertical pixels; keep the aspect ratio.
	cellH := (cellW*srcH + srcW/2) / srcW / 2
	if cellH < 1 {
		cellH = 1
	}
	if cellH > maxImageCellH {
		cellH = maxImageCellH
	}

	scaled := scaleBox(img, cellW, cellH*2)
	lines := make([]string, cellH)
	for y := 0; y < cellH; y++ {
		var b strings.Builder
		b.Grow(cellW * 22) // ~22 bytes per true-colour cell
		for x := 0; x < cellW; x++ {
			b.WriteString(halfBlockCell(scaled.At(x, y*2), scaled.At(x, y*2+1)))
		}
		lines[y] = b.String()
	}
	return lines
}

// scaleBox resizes img to w×h using area (box) averaging. For the common
// "photo downscaled to a small terminal" case this yields much smoother output
// than nearest-neighbour sampling, which drops most of the source detail.
func scaleBox(img image.Image, w, h int) *image.RGBA {
	src := img.Bounds()
	srcW, srcH := src.Dx(), src.Dy()
	if srcW <= 0 || srcH <= 0 || w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0 := y * srcH / h
		y1 := (y + 1) * srcH / h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0 := x * srcW / w
			x1 := (x + 1) * srcW / w
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, a, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					pr, pg, pb, pa := img.At(src.Min.X+sx, src.Min.Y+sy).RGBA()
					r += pr
					g += pg
					b += pb
					a += pa
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((r / n) >> 8),
				G: uint8((g / n) >> 8),
				B: uint8((b / n) >> 8),
				A: uint8((a / n) >> 8),
			})
		}
	}
	return dst
}

// halfBlockCell emits one ▀ cell with the top pixel as foreground and the
// bottom pixel as background, both in 24-bit true colour.
func halfBlockCell(top, bot color.Color) string {
	tr, tg, tb, _ := top.RGBA()
	br, bg, bb, _ := bot.RGBA()
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀",
		tr>>8, tg>>8, tb>>8, br>>8, bg>>8, bb>>8)
}
