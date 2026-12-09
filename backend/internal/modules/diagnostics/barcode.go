package diagnostics

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// Code39 protocol widths were checked against the primary ZXing Code39Reader
// symbol definitions. Only our generated D/S + hexadecimal identifiers encode.
// https://github.com/zxing/zxing/blob/master/core/src/main/java/com/google/zxing/oned/Code39Reader.java
var barcodeToken = regexp.MustCompile(`^[DS][0-9A-F]{32}$`)

func barcodeSVG(token string) (string, error) {
	if !barcodeToken.MatchString(token) {
		return "", invalid("Token label bukan accession/spesimen yang sah.")
	}
	codes := map[rune]int{'0': 0x034, '1': 0x121, '2': 0x061, '3': 0x160, '4': 0x031, '5': 0x130, '6': 0x070, '7': 0x025, '8': 0x124, '9': 0x064, 'A': 0x109, 'B': 0x049, 'C': 0x148, 'D': 0x019, 'E': 0x118, 'F': 0x058, 'S': 0x046, '*': 0x094}
	var bars strings.Builder
	x := 20
	for _, character := range "*" + token + "*" {
		pattern := codes[character]
		for j := 8; j >= 0; j-- {
			width := 2
			if pattern&(1<<j) != 0 {
				width = 6
			}
			if j%2 == 0 {
				fmt.Fprintf(&bars, `<rect x="%d" y="10" width="%d" height="64"/>`, x, width)
			}
			x += width
		}
		x += 2
	}
	width := x + 18
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="110" viewBox="0 0 %d 110" role="img" aria-label="Code39 %s"><rect width="100%%" height="100%%" fill="white"/><g fill="black">%s</g><text x="%d" y="98" text-anchor="middle" font-family="monospace" font-size="18">%s</text></svg>`, width, width, token, bars.String(), width/2, token), nil
}

func humanLabel(svg string, lines ...string) string {
	var rows []string
	for _, line := range lines {
		runes := []rune(line)
		for len(runes) > 100 {
			rows = append(rows, string(runes[:100]))
			runes = runes[100:]
		}
		if len(runes) > 0 {
			rows = append(rows, string(runes))
		}
	}
	height := 126 + len(rows)*22
	svg = strings.Replace(svg, `height="110"`, fmt.Sprintf(`height="%d"`, height), 1)
	svg = strings.Replace(svg, ` 110"`, fmt.Sprintf(` %d"`, height), 1)
	var metadata strings.Builder
	for i, row := range rows {
		fmt.Fprintf(&metadata, `<text x="20" y="%d" font-family="sans-serif" font-size="16">%s</text>`, 128+i*22, html.EscapeString(row))
	}
	return strings.TrimSuffix(svg, "</svg>") + metadata.String() + "</svg>"
}
