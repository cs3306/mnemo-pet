package skingen

import (
	"image"
	"image/color"
	"math"
)

const (
	canvas  = 128 // output frame size
	feetY   = 118 // the sprite stands on this row
	maxH    = 96  // sprite height budget (leaves headroom for jumps)
	maxW    = 104
	bgTolSq = 40 * 40
)

// hasAlpha reports whether the image already carries transparency.
func hasAlpha(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a < 0xff00 {
				return true
			}
		}
	}
	return false
}

func toNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}

func distSq(a, b color.NRGBA) int {
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return dr*dr + dg*dg + db*db
}

// removeBackground makes the background transparent by flood-filling from the
// border, using the average corner colour as the background colour.
func removeBackground(img *image.NRGBA) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	corners := []color.NRGBA{img.NRGBAAt(0, 0), img.NRGBAAt(w-1, 0), img.NRGBAAt(0, h-1), img.NRGBAAt(w-1, h-1)}
	var r, g, b int
	for _, c := range corners {
		r, g, b = r+int(c.R), g+int(c.G), b+int(c.B)
	}
	bg := color.NRGBA{uint8(r / 4), uint8(g / 4), uint8(b / 4), 255}
	seen := make([]bool, w*h)
	var stack []int
	push := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h || seen[y*w+x] {
			return
		}
		if distSq(img.NRGBAAt(x, y), bg) > bgTolSq {
			return
		}
		seen[y*w+x] = true
		stack = append(stack, y*w+x)
	}
	for x := 0; x < w; x++ {
		push(x, 0)
		push(x, h-1)
	}
	for y := 0; y < h; y++ {
		push(0, y)
		push(w-1, y)
	}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := p%w, p/w
		img.SetNRGBA(x, y, color.NRGBA{})
		push(x+1, y)
		push(x-1, y)
		push(x, y+1)
		push(x, y-1)
	}
}

// crop trims fully transparent margins. ok is false for an empty image.
func crop(img *image.NRGBA) (*image.NRGBA, bool) {
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, -1, -1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A > 8 {
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	if maxX < 0 {
		return nil, false
	}
	r := image.Rect(minX, minY, maxX+1, maxY+1)
	out := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			out.SetNRGBA(x, y, img.NRGBAAt(r.Min.X+x, r.Min.Y+y))
		}
	}
	return out, true
}

// scaleTo resizes with an area average (premultiplied), good for downscaling.
func scaleTo(src *image.NRGBA, w, h int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0, y1 := float64(y)*float64(sh)/float64(h), float64(y+1)*float64(sh)/float64(h)
		for x := 0; x < w; x++ {
			x0, x1 := float64(x)*float64(sw)/float64(w), float64(x+1)*float64(sw)/float64(w)
			var r, g, b, a, wsum float64
			for sy := int(y0); sy < int(math.Ceil(y1)) && sy < sh; sy++ {
				wy := math.Min(y1, float64(sy+1)) - math.Max(y0, float64(sy))
				for sx := int(x0); sx < int(math.Ceil(x1)) && sx < sw; sx++ {
					wx := math.Min(x1, float64(sx+1)) - math.Max(x0, float64(sx))
					wt := wx * wy
					c := src.NRGBAAt(sx, sy)
					al := float64(c.A) / 255
					r += float64(c.R) * al * wt
					g += float64(c.G) * al * wt
					b += float64(c.B) * al * wt
					a += al * wt
					wsum += wt
				}
			}
			if a > 0 && wsum > 0 {
				out.SetNRGBA(x, y, color.NRGBA{uint8(r/a + .5), uint8(g/a + .5), uint8(b/a + .5), uint8(255*a/wsum + .5)})
			}
		}
	}
	return out
}

func flipH(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(src.Bounds())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetNRGBA(w-1-x, y, src.NRGBAAt(x, y))
		}
	}
	return out
}

// sample does bilinear lookup in premultiplied space; outside is transparent.
func sample(src *image.NRGBA, fx, fy float64) (r, g, b, a float64) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	for j := 0; j < 2; j++ {
		for i := 0; i < 2; i++ {
			x, y := x0+i, y0+j
			wt := (1 - tx + float64(i)*(2*tx-1)) * (1 - ty + float64(j)*(2*ty-1))
			if x < 0 || y < 0 || x >= w || y >= h || wt == 0 {
				continue
			}
			c := src.NRGBAAt(x, y)
			al := float64(c.A) / 255
			r += float64(c.R) * al * wt
			g += float64(c.G) * al * wt
			b += float64(c.B) * al * wt
			a += al * wt
		}
	}
	return
}
