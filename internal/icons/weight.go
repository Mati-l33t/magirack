package icons

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image"
	_ "image/gif" // for its size
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// An icon can come from a website that was broken into, and everybody who opens
// MagiRack sees it. A small file can keep a browser busy for hours or fill its
// memory, so there are limits for what it has to draw.
const (
	mostParts  = 20_000
	mostPixels = 4096 * 4096
	// mostLevels and mostPaints keep the count itself short.
	mostLevels = 200
	mostPaints = 50

	pngStart = "\x89PNG\r\n\x1a\n"
	xhtml    = "http://www.w3.org/1999/xhtml"
)

// ErrHeavy is returned for an image that could stop a browser.
var ErrHeavy = errors.New("this image is too large or too complicated for an icon")

var (
	// reference finds every way to name another part: href="#a", url(#a) and url('#a').
	reference = regexp.MustCompile(`#([^"');]+)`)
	cssNotes  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssClass  = regexp.MustCompile(`^\w*\.([\w-]+)$`)
	cssFont   = regexp.MustCompile(`data:(font|application)/`)
	lineEnds  = strings.NewReplacer("\t", "", "\n", "", "\r", "")
)

// weighPicture checks the size of an image that is not a drawing.
func weighPicture(content []byte) error {
	if width, height, ok := webpSize(content); ok {
		return weighPixels(width, height)
	}
	if bytes.HasPrefix(content, []byte{0, 0}) {
		// An ICO file can have PNG images in it.
		for {
			start := bytes.Index(content, []byte(pngStart))
			if start < 0 {
				return nil
			}
			content = content[start:]
			if err := weighDecoded(content); err != nil {
				return err
			}
			content = content[len(pngStart):]
		}
	}
	return weighDecoded(content)
}

func weighDecoded(content []byte) error {
	config, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return ErrUnsupported
	}
	return weighPixels(config.Width, config.Height)
}

func weighPixels(width, height int) error {
	if width*height > mostPixels {
		return ErrHeavy
	}
	return nil
}

// webpSize reads the size of the three kinds of WebP images.
func webpSize(content []byte) (width, height int, ok bool) {
	if len(content) < 30 || string(content[:4]) != "RIFF" || string(content[8:12]) != "WEBP" {
		return 0, 0, false
	}
	number := func(at int) int { return int(binary.LittleEndian.Uint32(content[at:])) }
	switch string(content[12:16]) {
	case "VP8X":
		return number(24)&0xffffff + 1, number(26)>>8 + 1, true
	case "VP8L":
		bits := number(21)
		return bits&0x3fff + 1, bits>>14&0x3fff + 1, true
	default:
		size := number(26)
		return size & 0x3fff, size >> 16 & 0x3fff, true
	}
}

// part is an element of a drawing.
type part struct {
	name     string
	above    *part
	children []*part
	level    int
	classes  []string
	links

	// drawn has what the names of this part and of its classes belong to. paints
	// has those that fill it, also from the parts above.
	drawn, paints []*part

	weight int
	state  int
}

const (
	unweighed = iota
	weighing
	weighed
)

// links are the names of other parts that are drawn with one.
type links struct {
	// uses are drawn once, for example a mask.
	uses []string
	// fills are drawn for this part and for everything in it.
	fills []string
}

// add reads the names in the value of a property.
func (l *links) add(property, value string) {
	for _, match := range reference.FindAllStringSubmatch(lineEnds.Replace(value), -1) {
		names := []string{strings.TrimSpace(match[1])}
		if plain, err := url.PathUnescape(names[0]); err == nil && plain != names[0] {
			names = append(names, plain)
		}
		switch property {
		case "href", "mask", "clip-path", "filter":
			l.uses = append(l.uses, names...)
		default:
			l.fills = append(l.fills, names...)
		}
	}
}

// addStyle reads a list of properties.
func (l *links) addStyle(text string) {
	for line := range strings.SplitSeq(text, ";") {
		property, value, _ := strings.Cut(line, ":")
		l.add(strings.ToLower(strings.TrimSpace(property)), value)
	}
}

// drawing is an SVG file while it is read.
type drawing struct {
	// named can have several parts with one name, and then all of them count.
	named map[string][]*part
	// styled has what the styles add to the parts of a class.
	styled map[string]*links
	// loose is what styles add to other parts.
	loose links
	parts []*part
}

// weighDrawing counts what a browser has to draw for an SVG file. Parts that are
// used again count every time, because a few lines can otherwise repeat a shape
// a billion times.
func weighDrawing(content []byte) error {
	file := drawing{named: map[string][]*part{}, styled: map[string]*links{}}
	root := &part{}
	open := root
	decoder := xml.NewDecoder(bytes.NewReader(content))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ErrUnsupported
		}
		switch token := token.(type) {
		case xml.Directive:
			if bytes.Contains(token, []byte("<!ENTITY")) {
				return ErrHeavy
			}
		case xml.ProcInst:
			if token.Target == "xml-stylesheet" {
				return ErrHeavy
			}
		case xml.StartElement:
			if open, err = file.read(token, open); err != nil {
				return err
			}
		case xml.EndElement:
			open = open.above
		case xml.CharData:
			if open.name == "style" {
				if err := file.style(string(token)); err != nil {
					return err
				}
			}
		}
	}
	if len(file.find(file.loose.uses)) > 0 || len(file.find(file.loose.fills)) > 0 {
		return ErrHeavy
	}
	for _, item := range file.parts {
		if !file.connect(item) {
			return ErrHeavy
		}
	}
	if root.weigh() > mostParts {
		return ErrHeavy
	}
	return nil
}

func (d *drawing) read(element xml.StartElement, above *part) (*part, error) {
	result := &part{name: element.Name.Local, above: above, level: above.level + 1}
	above.children = append(above.children, result)
	d.parts = append(d.parts, result)
	// HTML in a drawing can have pictures and styles of its own.
	if len(d.parts) > mostParts || result.level > mostLevels || element.Name.Space == xhtml {
		return nil, ErrHeavy
	}
	for _, attribute := range element.Attr {
		name, value := attribute.Name.Local, attribute.Value
		switch {
		case name == "id":
			value, _, _ = strings.Cut(strings.NewReplacer(`"`, ";", "'", ";", ")", ";").Replace(value), ";")
			value = strings.TrimSpace(value)
			d.named[value] = append(d.named[value], result)
			continue
		case name == "class":
			result.classes = strings.Fields(value)
			continue
		case strings.Contains(value, `\`) && strings.Contains(value, "("):
			// It could hide a name.
			return nil, ErrHeavy
		}
		if err := weighInside(value); err != nil {
			return nil, err
		}
		if name == "style" {
			result.addStyle(value)
		} else {
			result.add(name, value)
		}
	}
	return result, nil
}

// weighInside checks a picture in an attribute. Only simple pictures can be
// there, because a drawing in a drawing would need the same count again.
func weighInside(value string) error {
	value = strings.TrimSpace(lineEnds.Replace(value))
	if !strings.Contains(strings.ToLower(value), "data:") {
		return nil
	}
	kind, data, _ := strings.Cut(value, ",")
	switch strings.ToLower(kind) {
	case "data:image/png;base64", "data:image/jpeg;base64", "data:image/jpg;base64", "data:image/gif;base64", "data:image/webp;base64":
		content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(data, " ", ""))
		if err != nil {
			return ErrUnsupported
		}
		return weighPicture(content)
	}
	return ErrHeavy
}

// style reads which parts the classes use. Styles that are more than a simple
// list could hide something, and icons have no need for them.
func (d *drawing) style(text string) error {
	text = cssNotes.ReplaceAllString(text, " ")
	lower := strings.ToLower(text)
	if strings.Contains(text, `\`) || strings.Count(lower, "data:") != len(cssFont.FindAllString(lower, -1)) {
		return ErrHeavy
	}
	var blocks []string
	start := 0
	for index, letter := range text {
		switch letter {
		case '{':
			if len(blocks) > 0 && !strings.HasPrefix(blocks[len(blocks)-1], "@") {
				return ErrHeavy
			}
			blocks = append(blocks, strings.TrimSpace(text[start:index]))
			start = index + 1
		case '}':
			if len(blocks) == 0 {
				return ErrHeavy
			}
			d.rule(blocks[len(blocks)-1], text[start:index])
			blocks = blocks[:len(blocks)-1]
			start = index + 1
		case ';':
			if len(blocks) == 0 {
				start = index + 1
			}
		}
	}
	if len(blocks) > 0 {
		return ErrHeavy
	}
	return nil
}

func (d *drawing) rule(selectors, body string) {
	for selector := range strings.SplitSeq(selectors, ",") {
		target := &d.loose
		if class := cssClass.FindStringSubmatch(strings.TrimSpace(selector)); class != nil {
			if d.styled[class[1]] == nil {
				d.styled[class[1]] = &links{}
			}
			target = d.styled[class[1]]
		}
		target.addStyle(body)
	}
}

// find returns the parts that are drawn again. Colours such as #fff are no
// names, and gradients are only colours too.
func (d *drawing) find(names []string) []*part {
	var found []*part
	for _, name := range names {
		for _, item := range d.named[name] {
			if item.name != "linearGradient" && item.name != "radialGradient" {
				found = append(found, item)
			}
		}
	}
	return found
}

// connect finds what a part draws besides its children. The part above has to
// come first. It returns false when that is too much.
func (d *drawing) connect(item *part) bool {
	item.drawn, item.paints = d.find(item.uses), append(d.find(item.fills), item.above.paints...)
	for _, class := range item.classes {
		if styled := d.styled[class]; styled != nil {
			item.drawn = append(item.drawn, d.find(styled.uses)...)
			item.paints = append(item.paints, d.find(styled.fills)...)
		}
	}
	// A marker is drawn at every corner of a line, and nobody counts those here.
	return len(item.paints) <= mostPaints && !slices.ContainsFunc(item.paints, func(paint *part) bool { return paint.name == "marker" })
}

// weigh returns how many parts are drawn for one, or more than mostParts.
func (p *part) weigh() int {
	const tooMany = mostParts + 1
	switch p.state {
	case weighed:
		return p.weight
	case weighing:
		// It would draw itself, without an end.
		return tooMany
	}
	p.state = weighing
	sum := func(parts []*part) (total int) {
		for _, item := range parts {
			if total += item.weigh(); total >= tooMany {
				return tooMany
			}
		}
		return total
	}
	own := 1 + sum(p.drawn)
	p.weight = min(own+own*sum(p.paints)+sum(p.children), tooMany)
	p.state = weighed
	return p.weight
}
