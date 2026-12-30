package icons

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"strings"
	"testing"
)

func svg(content string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64">` + content + `</svg>`
}

// layers repeats a shape ten times as often with every layer. The template of a
// layer gets its number and the one below.
func layers(first, layer, last string) string {
	const count = 8
	content := first
	for number := 1; number <= count; number++ {
		open, inside, end := strings.Cut(layer, "|")
		inside, closing, _ := strings.Cut(inside, "|")
		if !end {
			panic("a layer needs its repeated part between two bars")
		}
		text := open + strings.Repeat(inside, 10) + closing
		content += strings.NewReplacer("{n}", fmt.Sprint(number), "{below}", fmt.Sprint(number-1)).Replace(text)
	}
	return svg(content + strings.ReplaceAll(last, "{n}", fmt.Sprint(count)))
}

// pngOf has a header with a size and no picture.
func pngOf(width, height uint32) []byte {
	var small bytes.Buffer
	if err := png.Encode(&small, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		panic(err)
	}
	content := small.Bytes()
	binary.BigEndian.PutUint32(content[16:], width)
	binary.BigEndian.PutUint32(content[20:], height)
	binary.BigEndian.PutUint32(content[29:], crc32.ChecksumIEEE(content[12:29]))
	return content
}

func TestHeavyIcons(t *testing.T) {
	inside := func(kind string, content []byte) string {
		return svg(`<image href="data:image/` + kind + `;base64,` + base64.StdEncoding.EncodeToString(content) + `"/>`)
	}
	small := svg(`<rect width="9" height="9"/>`)
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00"), 0xff, 0x3f, 0, 0xff, 0x3f, 0)
	for name, content := range map[string]string{
		"a shape used again":   layers(`<g id="a0"><rect/></g>`, `<g id="a{n}">|<use xlink:href="#a{below}"/>|</g>`, `<use href="#a{n}"/>`),
		"written with codes":   layers(`<g id="a0"><rect/></g>`, `<g id="a{n}">|<use href="#%61{below}"/>|</g>`, `<use href="#a{n}"/>`),
		"names with spaces":    layers(`<g id="a 0"><rect/></g>`, `<g id="a {n}">|<use href="#a {below}"/>|</g>`, `<use href="#a {n}"/>`),
		"names with signs":     layers(`<g id="a;0"><rect/></g>`, `<g id="a;{n}">|<use href="#a;{below}"/>|</g>`, `<use href="#a;{n}"/>`),
		"set by an animation":  layers(`<g id="a0"><rect/></g>`, `<g id="a{n}">|<use><set attributeName="href" to="#a{below}"/></use>|</g>`, `<use href="#a{n}"/>`),
		"patterns":             layers(`<pattern id="a0"><rect/></pattern>`, `<pattern id="a{n}">|<rect fill="url(#a{below})"/>|</pattern>`, `<rect fill="url('#a{n}')"/>`),
		"patterns from above":  layers(`<pattern id="a0"><rect/></pattern>`, `<pattern id="a{n}"><g fill="url(#a{below})">|<rect/>|</g></pattern>`, `<rect fill="url(#a{n})"/>`),
		"patterns in a use":    layers(`<g id="ten"><rect/><rect/><rect/><rect/><rect/></g><pattern id="a0"><rect/></pattern>`, `<pattern id="a{n}"><use href="#ten" style="fill:url(#a{below})"/>||</pattern>`, `<rect fill="url(#a{n})"/>`),
		"masks":                layers(`<mask id="a0"><rect/></mask>`, `<mask id="a{n}">|<rect mask="url( #a{below} )"/>|</mask>`, `<rect mask="url(#a{n})"/>`),
		"masks in styles":      layers(`<mask id="a0"><rect/></mask>`, `<style>.c{n} { mask: url("#a{below}") }</style><mask id="a{n}">|<rect class="b c{n}"/>|</mask>`, `<rect mask="url(#a{n})"/>`),
		"styles for all":       layers(`<mask id="a0"><rect/></mask>`, `<style>mask rect{mask:url(#a{below})}</style><mask id="a{n}">|<rect/>|</mask>`, ``),
		"hidden in styles":     svg(`<mask id="a"/><style>.a{mask:\75rl(#a)}</style>`),
		"styles in styles":     svg(`<mask id="a"/><style>.a{.b{mask:url(#a)}}</style>`),
		"hidden in a part":     svg(`<mask id="a"/><rect mask="\75rl(#a)"/>`),
		"a shape in itself":    svg(`<g id="a"><use href="#a"/></g>`),
		"corners of a line":    svg(`<marker id="a"><rect/></marker><path marker-mid="url(#a)" d="M0 0"/>`),
		"entities":             `<!DOCTYPE svg [<!ENTITY a "<g/>">]>` + small,
		"another style sheet":  `<?xml-stylesheet href="data:text/css,a"?>` + small,
		"HTML":                 svg(`<foreignObject><p xmlns="http://www.w3.org/1999/xhtml"/></foreignObject>`),
		"many parts":           svg(strings.Repeat("<g/>", mostParts+1)),
		"many levels":          svg(strings.Repeat("<g>", 5000) + strings.Repeat("</g>", 5000)),
		"a drawing in it":      inside("svg+xml", []byte(small)),
		"one with a line end":  svg(`<image href="da&#10;ta:image/svg+xml,a"/>`),
		"one in a style":       svg(`<style>svg{background:url(data:image/svg+xml,a)}</style>`),
		"a large image":        string(pngOf(30000, 30000)),
		"a large image in it":  inside("png", pngOf(30000, 30000)),
		"a large image in ICO": "\x00\x00\x01\x00\x01\x00" + strings.Repeat("\x00", 16) + string(pngOf(30000, 30000)),
		"a large WebP image":   string(webp),
	} {
		if _, err := identify([]byte(content)); !errors.Is(err, ErrHeavy) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, content := range map[string]string{
		"a colour with the name of a part": svg(`<g id="fff"/><rect fill="#fff"/>`),
		"gradients": svg(`<defs><linearGradient id="a"><stop stop-color="#fff"/></linearGradient><radialGradient id="b" xlink:href="#a"/>` +
			`<style>.a{fill:url(#a)}path{fill:url(#b)}</style></defs>` + strings.Repeat(`<path class="a" d="M0 0"/>`, 500)),
		"from a drawing program": `<?xml version="1.0" encoding="UTF-8"?><!-- made with a program --><!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">` +
			svg(`<style type="text/css"><![CDATA[ .st0{clip-path:url(#SVGID_2_);} .st1,.st2{fill:none;} @media(prefers-color-scheme:dark){.st1{fill:#fff}} ]]></style>`+
				`<defs><path id="SVGID_1_" d="M0 0"/></defs><clipPath id="SVGID_2_"><use xlink:href="#SVGID_1_" style="overflow:visible"/></clipPath><g class="st0" data-name="C:\icons">`+strings.Repeat(`<path class="st1"/>`, 300)+`</g>`),
		"with a mask":    svg(`<mask id="b"><use href="#a"/></mask><use fill="url(#c)" href="#a"/><g mask="url(#b)" filter="url(#f)"><path/></g><filter id="f"><feOffset/></filter><pattern id="c"><path/></pattern><path id="a"/>`),
		"with a picture": inside("png", pngOf(512, 512)),
		"a photo":        string(pngOf(4000, 3000)),
	} {
		if _, err := identify([]byte(content)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
