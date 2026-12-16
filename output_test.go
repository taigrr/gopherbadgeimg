package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Parse the generated source as a consumer would, checking every literal rather
// than relying on substring matches that could miss truncation or reordering.
func TestGeneratedGoRoundTrip(t *testing.T) {
	allBytes := make([]byte, 256)
	for index := range allBytes {
		allBytes[index] = byte(index)
	}
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"nil", nil},
		{"empty", []byte{}},
		{"before-line-boundary", allBytes[:31]},
		{"line-boundary", allBytes[:32]},
		{"after-line-boundary", allBytes[:33]},
		{"all-byte-values", allBytes},
	} {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "generated.go")
			if err := WriteToGoFile(filename, "badgePixels", test.data); err != nil {
				t.Fatal(err)
			}
			source, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.ParseComments|parser.AllErrors)
			if err != nil {
				t.Fatalf("invalid generated Go: %v", err)
			}
			if !ast.IsGenerated(source) || source.Name.Name != "main" {
				t.Fatal("expected generated main package")
			}
			if len(source.Decls) != 1 {
				t.Fatalf("got %d declarations, want one", len(source.Decls))
			}
			declaration, ok := source.Decls[0].(*ast.GenDecl)
			if !ok || declaration.Tok != token.VAR || len(declaration.Specs) != 1 {
				t.Fatal("expected one variable declaration")
			}
			value, ok := declaration.Specs[0].(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != "badgePixels" || len(value.Values) != 1 {
				t.Fatal("expected badgePixels initializer")
			}
			literal, ok := value.Values[0].(*ast.CompositeLit)
			if !ok {
				t.Fatal("expected composite literal")
			}
			slice, ok := literal.Type.(*ast.ArrayType)
			if !ok || slice.Len != nil {
				t.Fatal("expected slice type")
			}
			element, ok := slice.Elt.(*ast.Ident)
			if !ok || element.Name != "byte" {
				t.Fatal("expected byte elements")
			}
			decoded := make([]byte, len(literal.Elts))
			for index, expression := range literal.Elts {
				number, ok := expression.(*ast.BasicLit)
				if !ok || number.Kind != token.INT {
					t.Fatalf("element %d is not an integer literal", index)
				}
				parsed, err := strconv.ParseUint(number.Value, 0, 8)
				if err != nil {
					t.Fatalf("element %d is not a byte: %v", index, err)
				}
				decoded[index] = byte(parsed)
			}
			if !bytes.Equal(decoded, test.data) {
				t.Fatalf("decoded %x, want %x", decoded, test.data)
			}
		})
	}
}

func TestOutputWritersReplaceExistingFiles(t *testing.T) {
	for _, test := range []struct {
		name  string
		write func(string, []byte) error
	}{
		{"binary", WriteToBinFile},
		{"Go", func(filename string, data []byte) error {
			return WriteToGoFile(filename, "pixels", data)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			actual := filepath.Join(directory, "actual")
			expected := filepath.Join(directory, "expected")
			for _, data := range [][]byte{{0x00, 0xFF}, nil} {
				// A longer previous file must leave no trailing bytes after replacement.
				if err := os.WriteFile(actual, bytes.Repeat([]byte{0xAA}, 4096), 0600); err != nil {
					t.Fatal(err)
				}
				if err := test.write(actual, data); err != nil {
					t.Fatal(err)
				}
				if err := test.write(expected, data); err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(actual)
				if err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(expected)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("replacement retained stale content: got %d bytes, want %d", len(got), len(want))
				}
				if test.name == "binary" && !bytes.Equal(got, data) {
					t.Fatalf("binary output %x, want %x", got, data)
				}
			}
		})
	}
}
