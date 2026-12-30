package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
)

func TestLoadImgRegisteredFormats(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		source.Set(0, y, color.Black)
		source.Set(1, y, color.White)
		source.Set(2, y, color.Black)
	}
	for _, format := range []struct {
		name   string
		encode func(io.Writer, image.Image) error
	}{
		{"png", png.Encode},
		{"jpeg", func(w io.Writer, img image.Image) error { return jpeg.Encode(w, img, &jpeg.Options{Quality: 100}) }},
		{"bmp", bmp.Encode},
	} {
		t.Run(format.name, func(t *testing.T) {
			var encoded bytes.Buffer
			if err := format.encode(&encoded, source); err != nil {
				t.Fatal(err)
			}
			// Detection must use the file contents, not the extension in the CLI usage.
			path := filepath.Join(t.TempDir(), "image.dat")
			if err := os.WriteFile(path, encoded.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			decoded, err := LoadImg(path)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds() != source.Bounds() {
				t.Fatalf("bounds = %v, want %v", decoded.Bounds(), source.Bounds())
			}
			// Verify decoded pixels survive the actual badge conversion pipeline.
			if got := ImgToBytes(3, 2, decoded); !bytes.Equal(got, []byte{0xCC}) {
				t.Fatalf("bitmap = % X, want CC", got)
			}
			t.Run("truncated", func(t *testing.T) {
				if err := os.WriteFile(path, encoded.Bytes()[:len(encoded.Bytes())/2], 0600); err != nil {
					t.Fatal(err)
				}
				decoded, err := LoadImg(path)
				if err == nil || decoded != nil {
					t.Fatalf("truncated input returned image %v, error %v", decoded, err)
				}
			})
		})
	}
}

func TestRunInvalidInputPreservesOutputs(t *testing.T) {
	for _, command := range []string{"profile", "splash"} {
		for _, input := range []string{"missing", "empty", "corrupt", "directory"} {
			t.Run(command+"/"+input, func(t *testing.T) {
				dir := t.TempDir()
				t.Chdir(dir)
				path := filepath.Join(dir, "input.png")
				switch input {
				case "empty":
					if err := os.WriteFile(path, nil, 0600); err != nil {
						t.Fatal(err)
					}
				case "corrupt":
					if err := os.WriteFile(path, []byte("not an image"), 0600); err != nil {
						t.Fatal(err)
					}
				case "directory":
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				}
				outputs := []string{command + "-generated.go", command + ".bin"}
				sentinel := []byte("existing output must survive")
				for _, output := range outputs {
					if err := os.WriteFile(output, sentinel, 0600); err != nil {
						t.Fatal(err)
					}
				}
				err := run([]string{"gopherbadgeimg", command, path})
				if err == nil {
					t.Fatal("invalid input accepted")
				}
				if input == "missing" {
					if !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("missing-file cause not preserved: %v", err)
					}
				} else if !strings.Contains(err.Error(), "error loading source image:") {
					t.Fatalf("missing decode context: %v", err)
				}
				for _, output := range outputs {
					got, err := os.ReadFile(output)
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(got, sentinel) {
						t.Fatalf("%s overwritten on invalid input", output)
					}
				}
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				wantCount := 3
				if input == "missing" {
					wantCount = 2
				}
				if len(entries) != wantCount {
					t.Fatalf("unexpected files: %v", entries)
				}
			})
		}
	}
}
