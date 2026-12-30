// Package skingen turns one picture of a character into a complete skin:
// it removes a plain background, fits the character into a 128x128 frame and
// derives every animation (breathing, walking hops, a wave, a bow, ...) by
// squashing, tilting and moving that single sprite. Standard library only.
package skingen

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
)

// Options controls Generate.
type Options struct {
	Name       string // directory / skin name, [a-z0-9-]
	Label      string // menu label (defaults to Name)
	FlipH      bool   // mirror the picture; frames must face right
	KeepBG     bool   // do not remove the background
	OutDir     string // parent directory; the skin goes to OutDir/Name
	Theme      string // optional theme id (defaults to Name)
	ThemeLabel string
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// pose describes one frame as a transform of the base sprite. The pivot is
// the middle of the feet, so squashing and tilting keep the character grounded.
type pose struct {
	sx, sy float64 // scale
	rot    float64 // radians, positive leans right
	dx, dy float64 // pixels, negative dy is up
}

func p(sx, sy, rot, dx, dy float64) pose { return pose{sx, sy, rot, dx, dy} }

type anim struct {
	fps   int
	loop  bool
	poses []pose
}

func sine(n int, f func(t float64) pose) []pose {
	out := make([]pose, n)
	for i := range out {
		out[i] = f(float64(i) / float64(n))
	}
	return out
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// animations lists every action the core knows, in the order of docs/SKINS.md.
func animations() map[string]anim {
	arc := func(t float64) float64 { return math.Sin(math.Pi * t) } // 0..1..0
	return map[string]anim{
		"idle": {3, true, sine(4, func(t float64) pose {
			b := math.Sin(2 * math.Pi * t)
			return p(1-0.015*b, 1+0.03*b, 0, 0, 0)
		})},
		"blink": {10, false, []pose{p(1, 1, 0, 0, 0), p(1.02, .96, 0, 0, 0), p(1.04, .92, 0, 0, 0), p(1.02, .96, 0, 0, 0), p(1, 1, 0, 0, 0)}},
		"walk": {10, true, sine(6, func(t float64) pose {
			return p(1, 1, 0.07*math.Sin(2*math.Pi*t), 0, -5*math.Abs(math.Sin(2*math.Pi*t)))
		})},
		"sit":   {2, true, []pose{p(1.07, .9, 0, 0, 0), p(1.06, .92, 0.02, 0, 0)}},
		"sleep": {2, true, []pose{p(1.08, .88, .14, 2, 0), p(1.1, .86, .14, 2, 0), p(1.08, .88, .14, 2, 0)}},
		"wave": {6, false, sine(7, func(t float64) pose {
			return p(1, 1, 0.16*math.Sin(3*2*math.Pi*t)*arc(t)*1.4, 0, 0)
		})},
		"happy": {10, false, sine(9, func(t float64) pose {
			j := arc(t)
			return p(lerp(1.08, .96, j), lerp(.9, 1.06, j), 0.08*math.Sin(2*math.Pi*t), 0, -20*j)
		})},
		"think": {3, true, []pose{p(1, 1, -.07, -1, 0), p(1, 1.01, -.09, -1, 0)}},
		"apologize": {5, false, sine(6, func(t float64) pose {
			b := arc(t)
			return p(1+.03*b, 1-.08*b, .42*b, 3*b, 0)
		})},
		"drag":  {4, true, []pose{p(.95, 1.08, .08, 0, -6), p(.95, 1.08, -.08, 0, -6)}},
		"react": {9, false, []pose{p(1, 1, 0, 0, 0), p(1.12, .88, 0, 0, 0), p(.94, 1.1, 0, 0, -6), p(1.03, .97, 0, 0, 0), p(1, 1, 0, 0, 0)}},
		"notify": {6, false, sine(7, func(t float64) pose {
			j := math.Abs(math.Sin(2 * math.Pi * t * 1.5))
			return p(lerp(1.05, .97, j), lerp(.95, 1.04, j), 0, 0, -12*j)
		})},
	}
}

// Prepare returns the 128x128 base sprite and the sprite's height in pixels.
func Prepare(src image.Image, opt Options) (*image.NRGBA, int, error) {
	im := toNRGBA(src)
	if !opt.KeepBG && !hasAlpha(src) {
		removeBackground(im)
	}
	im, ok := crop(im)
	if !ok {
		return nil, 0, errors.New("picture is empty after removing the background; try -keep-bg or a picture with a plain background")
	}
	if opt.FlipH {
		im = flipH(im)
	}
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	k := math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	nw, nh := max(1, int(float64(w)*k+.5)), max(1, int(float64(h)*k+.5))
	im = scaleTo(im, nw, nh)
	base := image.NewNRGBA(image.Rect(0, 0, canvas, canvas))
	draw.Draw(base, image.Rect((canvas-nw)/2, feetY-nh, (canvas-nw)/2+nw, feetY), im, image.Point{}, draw.Src)
	return base, nh, nil
}

// Render draws base transformed by ps.
func Render(base *image.NRGBA, ps pose) *image.NRGBA {
	out := image.NewNRGBA(base.Bounds())
	cx, cy := float64(canvas)/2, float64(feetY)
	sin, cos := math.Sin(-ps.rot), math.Cos(-ps.rot)
	for y := 0; y < canvas; y++ {
		for x := 0; x < canvas; x++ {
			// inverse mapping: undo translate, rotate, scale around the feet
			ux, uy := float64(x)+.5-cx-ps.dx, float64(y)+.5-cy-ps.dy
			rx, ry := ux*cos-uy*sin, ux*sin+uy*cos
			fx, fy := rx/ps.sx+cx-.5, ry/ps.sy+cy-.5
			r, g, b, a := sample(base, fx, fy)
			if a <= 0.003 {
				continue
			}
			out.SetNRGBA(x, y, color.NRGBA{clamp(r / a), clamp(g / a), clamp(b / a), clamp(a * 255)})
		}
	}
	return out
}

func clamp(v float64) uint8 {
	return uint8(math.Max(0, math.Min(255, v+.5)))
}

func writePNG(path string, im image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, im); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Generate writes OutDir/Name/{pet.json, <anim>_<i>.png}. It refuses to
// overwrite an existing skin directory.
func Generate(src image.Image, opt Options) (string, error) {
	if !nameRe.MatchString(opt.Name) {
		return "", fmt.Errorf("skin name %q must be lowercase letters, digits and '-' (max 40)", opt.Name)
	}
	dir := filepath.Join(opt.OutDir, opt.Name)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("%s already exists; pick another name or delete it first", dir)
	}
	base, h, err := Prepare(src, opt)
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(opt.OutDir, ".skingen-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	anims := map[string]any{}
	for name, a := range animations() {
		files := make([]string, len(a.poses))
		for i, ps := range a.poses {
			files[i] = fmt.Sprintf("%s_%d.png", name, i)
			if err := writePNG(filepath.Join(tmp, files[i]), Render(base, ps)); err != nil {
				return "", err
			}
		}
		anims[name] = map[string]any{"frames": files, "fps": a.fps, "loop": a.loop}
	}
	label := opt.Label
	if label == "" {
		label = opt.Name
	}
	theme, themeLabel := opt.Theme, opt.ThemeLabel
	if theme == "" {
		theme, themeLabel = opt.Name, firstNonEmpty(opt.ThemeLabel, label)
	}
	man := map[string]any{
		"name": opt.Name, "label": label, "theme": theme,
		"size": []int{canvas, canvas}, "anims": anims,
		"bubble_anchor": []float64{.5, math.Round(float64(feetY-h)/canvas*100) / 100},
	}
	if themeLabel != "" {
		man["theme_label"] = themeLabel
	}
	body, _ := json.MarshalIndent(man, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, "pet.json"), body, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	return dir, os.Chmod(dir, 0o755)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
