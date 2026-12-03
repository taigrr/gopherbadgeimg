package main

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestImgToBytes_BitmapLayout(t *testing.T) {
	tests := []struct {
		name          string
		rows          []string
		width, height int
		want          []byte
	}{
		// Columns are packed top-to-bottom, with the first pixel in the high bit.
		{"column order", []string{"#..", ".#.", "..#", "#..", ".#.", "..#", "#..", ".#."}, 3, 8, []byte{0x92, 0x49, 0x24}},
		// Column boundaries need not coincide with byte boundaries; unused bits stay zero.
		{"cross byte boundary", []string{"#..", ".#.", "..#", "#..", ".#."}, 3, 5, []byte{0x92, 0x48}},
		{"upscale", []string{"#.", ".#"}, 4, 4, []byte{0xCC, 0x33}},
		{"downscale", []string{"##..", "##..", "..##", "..##"}, 2, 2, []byte{0x90}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Nonzero (and negative) source origins must not crop or shift the result.
			for _, origin := range []image.Point{{}, {X: 7, Y: -3}} {
				bounds := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(len(test.rows[0]), len(test.rows)))}
				source := image.NewRGBA(bounds)
				for row, pixels := range test.rows {
					for column, pixel := range pixels {
						shade := color.White
						if pixel == '#' {
							shade = color.Black
						}
						source.Set(origin.X+column, origin.Y+row, shade)
					}
				}
				before := bytes.Clone(source.Pix)
				got := ImgToBytes(test.width, test.height, source)
				if !bytes.Equal(got, test.want) {
					t.Errorf("origin %v: got % X, want % X", origin, got, test.want)
				}
				if !bytes.Equal(source.Pix, before) {
					t.Errorf("origin %v: source pixels modified", origin)
				}
			}
		})
	}
}
