package diagnostics

import (
	"encoding/xml"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
)

// The production Code39 encoder is decoded independently by ZXing, from the
// rendered bar geometry rather than SVG title/text attributes or encoder data.
// Physical printer/scanner acceptance remains a separate RS pilot exercise.
func TestBarcodeSVGIndependentlyDecodes(t *testing.T) {
	type svgRect struct {
		X      string `xml:"x,attr"`
		Y      string `xml:"y,attr"`
		Width  string `xml:"width,attr"`
		Height string `xml:"height,attr"`
		Fill   string `xml:"fill,attr"`
	}
	for _, token := range []string{"D0123456789ABCDEF0123456789ABCDEF", "SFFFFFFFFFFFFFFFF0000000000000000", "D9876543210FEDCBA9876543210FEDCBA"} {
		svg, err := barcodeSVG(token)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(svg, "<script") || strings.Contains(svg, "href=") {
			t.Fatal("label embeds active/external content")
		}
		var parsed struct {
			Width   string    `xml:"width,attr"`
			Height  string    `xml:"height,attr"`
			ViewBox string    `xml:"viewBox,attr"`
			Rects   []svgRect `xml:"rect"`
			Groups  []struct {
				Rects []svgRect `xml:"rect"`
			} `xml:"g"`
		}
		if err = xml.Unmarshal([]byte(svg), &parsed); err != nil {
			t.Fatal(err)
		}
		number := func(value string) int {
			t.Helper()
			if value == "" {
				return 0
			}
			v, e := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64)
			if e != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
				t.Fatal("invalid SVG coordinate")
			}
			return int(math.Round(v))
		}
		width, height := number(parsed.Width), number(parsed.Height)
		if width == 0 || height == 0 {
			parts := strings.Fields(parsed.ViewBox)
			if len(parts) != 4 {
				t.Fatal("missing label dimensions")
			}
			width, height = number(parts[2]), number(parts[3])
		}
		if width < 100 || width > 10000 || height < 20 || height > 1000 {
			t.Fatal("invalid barcode canvas")
		}
		canvas := image.NewGray(image.Rect(0, 0, width, height))
		draw.Draw(canvas, canvas.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
		bars := 0
		rects := parsed.Rects
		for _, group := range parsed.Groups {
			rects = append(rects, group.Rects...)
		}
		for _, rect := range rects {
			if rect.Fill == "white" || rect.Fill == "#fff" || rect.Fill == "#ffffff" {
				continue
			}
			x, y, w, h := number(rect.X), number(rect.Y), number(rect.Width), number(rect.Height)
			if w == 0 || h == 0 {
				continue
			}
			bars++
			draw.Draw(canvas, image.Rect(x, y, x+w, y+h), &image.Uniform{color.Black}, image.Point{}, draw.Src)
		}
		if bars < 100 {
			t.Fatal("SVG is not an actual barcode")
		}
		bitmap, e := gozxing.NewBinaryBitmapFromImage(canvas)
		if e != nil {
			t.Fatal(e)
		}
		decoded, e := oned.NewCode39Reader().Decode(bitmap, nil)
		if e != nil {
			t.Fatalf("barcode not independently readable: %v", e)
		}
		if decoded.GetText() != token || decoded.GetBarcodeFormat() != gozxing.BarcodeFormat_CODE_39 {
			t.Fatalf("decoded label differs: want %s, got %s (%v)", token, decoded.GetText(), decoded.GetBarcodeFormat())
		}
	}
	for _, invalid := range []string{"", "lowercase", "D<script>", strings.Repeat("A", 1000)} {
		if _, err := barcodeSVG(invalid); err == nil {
			t.Fatal("invalid token accepted")
		}
	}
}
