package skingen

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"mnemo-pet/internal/skin"
)

// a red blob on a flat white background, like a typical "character on white" picture
func blob() *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, 200, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 200; x++ {
			im.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			dx, dy := float64(x-100), float64(y-170)
			if dx*dx/(60*60)+dy*dy/(100*100) < 1 {
				im.SetNRGBA(x, y, color.NRGBA{220, 40, 40, 255})
			}
		}
	}
	return im
}

func TestGenerateLoadsAsSkin(t *testing.T) {
	out := t.TempDir()
	dir, err := Generate(blob(), Options{Name: "blob", Label: "红团", OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	lib := skin.Scan([]string{out})
	s := lib.Skins["blob"]
	if s == nil || len(lib.Warnings) != 0 {
		t.Fatalf("skin must load cleanly: %v", lib.Warnings)
	}
	if _, ok := s.Manifest.Anims["idle"]; !ok || len(s.Manifest.Anims) != len(animations()) {
		t.Fatalf("anims: %d", len(s.Manifest.Anims))
	}
	for name, a := range s.Manifest.Anims {
		for _, f := range a.Frames {
			fh, err := os.Open(filepath.Join(dir, f))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			im, err := png.Decode(fh)
			fh.Close()
			if err != nil || im.Bounds().Dx() != 128 || im.Bounds().Dy() != 128 {
				t.Fatalf("%s: bad frame %v", name, err)
			}
			if _, _, _, a := im.At(0, 0).RGBA(); a != 0 {
				t.Fatalf("%s: corner must be transparent", name)
			}
			opaque := 0
			for y := 0; y < 128; y++ {
				for x := 0; x < 128; x++ {
					if _, _, _, a := im.At(x, y).RGBA(); a > 0x8000 {
						opaque++
					}
				}
			}
			if opaque < 1500 {
				t.Fatalf("%s/%s: character vanished (%d opaque px)", name, f, opaque)
			}
		}
	}
	if _, err := Generate(blob(), Options{Name: "blob", OutDir: out}); err == nil {
		t.Fatal("must not overwrite an existing skin")
	}
	if _, err := Generate(blob(), Options{Name: "../x", OutDir: out}); err == nil {
		t.Fatal("bad names must be rejected")
	}
}

func TestEmptyPictureIsAnError(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 50, 50))
	for i := range im.Pix {
		im.Pix[i] = 255 // opaque white everywhere: all background
	}
	if _, err := Generate(im, Options{Name: "none", OutDir: t.TempDir()}); err == nil {
		t.Fatal("a picture that is all background must fail with a hint")
	}
}

func TestFeetStayGrounded(t *testing.T) {
	base, _, err := Prepare(blob(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	// squashing and tilting must not lift the lowest pixel above the feet row (idle/sit/apologize)
	for _, ps := range []pose{p(1.07, .9, 0, 0, 0), p(1, 1, 0, 0, 0)} {
		fr := Render(base, ps)
		low := -1
		for y := 0; y < 128; y++ {
			for x := 0; x < 128; x++ {
				if fr.NRGBAAt(x, y).A > 128 {
					low = y
				}
			}
		}
		if low < feetY-3 || low > feetY+1 {
			t.Fatalf("lowest opaque row %d, want about %d", low, feetY)
		}
	}
}
