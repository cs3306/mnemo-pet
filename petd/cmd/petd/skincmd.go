package main

import (
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"mnemo-pet/internal/config"
	"mnemo-pet/internal/skingen"
)

// skinFromImage implements `petd skin-from-image [flags] picture.png`.
func skinFromImage(args []string) int {
	fs := flag.NewFlagSet("skin-from-image", flag.ContinueOnError)
	name := fs.String("name", "", "skin name: lowercase letters, digits, '-' (default: the picture's file name)")
	label := fs.String("label", "", "name shown in the menu (default: the skin name)")
	out := fs.String("out", filepath.Join(envOr("PET_DATA_DIR", config.DefaultDataDir()), "skins"), "parent directory for the new skin")
	flip := fs.Bool("flip", false, "mirror the picture (frames must face right)")
	keepBG := fs.Bool("keep-bg", false, "keep the picture's background instead of removing it")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: petd skin-from-image [flags] picture.(png|jpg|gif)")
		fs.PrintDefaults()
	}
	// flags may come after the picture path
	var pic string
	rest := args
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		rest = fs.Args()
		if len(rest) > 0 {
			if pic != "" {
				fmt.Fprintln(os.Stderr, "only one picture at a time")
				return 2
			}
			pic, rest = rest[0], rest[1:]
		}
	}
	if pic == "" {
		fs.Usage()
		return 2
	}
	if *name == "" {
		base := filepath.Base(pic)
		*name = sanitizeName(base[:len(base)-len(filepath.Ext(base))])
	}
	f, err := os.Open(pic)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: not a readable png/jpg/gif: %v\n", pic, err)
		return 1
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	dir, err := skingen.Generate(img, skingen.Options{Name: *name, Label: *label, FlipH: *flip, KeepBG: *keepBG, OutDir: *out})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(dir)
	fmt.Println("done: within a minute it appears under the menu 外观 ▸ 手动选款式")
	return 0
}

func sanitizeName(s string) string {
	var b []rune
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b = append(b, r)
		case r >= 'A' && r <= 'Z':
			b = append(b, r+32)
		default:
			if len(b) > 0 && b[len(b)-1] != '-' {
				b = append(b, '-')
			}
		}
	}
	for len(b) > 0 && b[len(b)-1] == '-' {
		b = b[:len(b)-1]
	}
	if len(b) > 40 {
		b = b[:40]
	}
	if len(b) == 0 {
		return "skin"
	}
	return string(b)
}
