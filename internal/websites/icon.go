package websites

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	iconTimeout = 8 * time.Second
	// longestHead is how much of a page is searched for its icons.
	longestHead = 512 << 10
	largestIcon = 1 << 20
	mostIcons   = 6

	touchIconSize = 180
	plainIconSize = 32
	// enoughPixels is as sharp as MagiRack can show an icon.
	enoughPixels = 128
)

var (
	errNoIcon = errors.New("the website has no icon")
	errPortal = errors.New("a login page of another website answers")
	errInside = errors.New("a website on the internet leads to a device at home")

	comments   = regexp.MustCompile(`(?s)<!--.*?-->`)
	tags       = regexp.MustCompile(`(?is)<(link|base)\s((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	attributes = regexp.MustCompile(`(?s)([a-zA-Z-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)

	// sharedNetwork is used by providers and by private networks such as Tailscale.
	sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")
)

// Icon finds the picture that a browser shows for a website. It passes the
// possible ones to save, the best first, until it accepts one.
func Icon(ctx context.Context, address string, save func(content []byte) (id string, err error)) (id string, err error) {
	ctx, cancel := context.WithTimeout(ctx, iconTimeout)
	defer cancel()
	page, err := url.Parse(address)
	if err != nil {
		return "", ErrAddress
	}
	var seen certificates
	client := newClient((&border{}).dial, &seen)
	follow := client.CheckRedirect
	client.CheckRedirect = func(next *http.Request, before []*http.Request) error {
		// The icon of a login page in front of several websites would be the wrong one.
		if from := before[0].URL; next.URL.Hostname() != from.Hostname() && strings.Contains(next.URL.RequestURI(), from.Hostname()) {
			return errPortal
		}
		return follow(next, before)
	}

	last := errNoIcon
	for _, link := range iconLinks(ctx, client, page) {
		content, err := readIcon(ctx, client, link)
		if err == nil {
			id, err = save(content)
		}
		if err == nil {
			return id, nil
		}
		last = err
	}
	return "", last
}

// iconLinks returns the addresses at which a website can have an icon.
func iconLinks(ctx context.Context, client *http.Client, page *url.URL) []*url.URL {
	links := []*url.URL{}
	// Pages with an error or a login have icons as well.
	if response, err := get(ctx, client, page); err == nil {
		head, _ := io.ReadAll(io.LimitReader(response.Body, longestHead))
		response.Body.Close()
		page = response.Request.URL
		links = findIcons(string(head), page)
	}
	usual := page.ResolveReference(&url.URL{Path: "/favicon.ico"})
	return append(links[:min(len(links), mostIcons-1)], usual)
}

func readIcon(ctx context.Context, client *http.Client, link *url.URL) ([]byte, error) {
	if link.Scheme == "data" {
		return readData(link.Opaque)
	}
	response, err := get(ctx, client, link)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, StatusError(response.StatusCode)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, largestIcon+1))
	if err == nil && len(content) > largestIcon {
		err = errNoIcon
	}
	return content, err
}

// readData returns what a data address has after "data:".
func readData(text string) ([]byte, error) {
	kind, content, _ := strings.Cut(text, ",")
	content, err := url.PathUnescape(content)
	if err == nil && strings.HasSuffix(kind, ";base64") {
		return base64.StdEncoding.DecodeString(content)
	}
	return []byte(content), err
}

// picture is an icon that a page names.
type picture struct {
	link *url.URL
	size int
	// touch is 1 for the icon of phones. It has a background, so it is easy to
	// see in every theme.
	touch int
	// special is 1 for one that is made for some displays or colours only.
	special int
}

// findIcons returns the icons that a page names, the best first.
func findIcons(text string, page *url.URL) []*url.URL {
	pictures, base := []picture{}, page
	for _, tag := range tags.FindAllStringSubmatch(comments.ReplaceAllString(text, ""), -1) {
		values := map[string]string{}
		for _, part := range attributes.FindAllStringSubmatch(tag[2], -1) {
			values[strings.ToLower(part[1])] = html.UnescapeString(part[2] + part[3] + part[4])
		}
		link, err := parseLink(values["href"])
		if err != nil || values["href"] == "" {
			continue
		}
		if strings.EqualFold(tag[1], "base") {
			base = page.ResolveReference(link)
		} else if icon, ok := readPicture(values, link); ok {
			pictures = append(pictures, icon)
		}
	}
	slices.SortStableFunc(pictures, func(a, b picture) int {
		return cmp.Or(a.special-b.special, min(b.size, enoughPixels)-min(a.size, enoughPixels), b.touch-a.touch, a.size-b.size)
	})
	links := []*url.URL{}
	for _, icon := range pictures {
		link := base.ResolveReference(icon.link)
		if link.Scheme == "http" || link.Scheme == "https" || link.Scheme == "data" {
			links = append(links, link)
		}
	}
	return links
}

// parseLink also accepts pictures inside of the page, which are not always
// written like an address has to be.
func parseLink(text string) (*url.URL, error) {
	text = strings.TrimSpace(text)
	if len(text) > 5 && strings.EqualFold(text[:5], "data:") {
		return &url.URL{Scheme: "data", Opaque: text[5:]}, nil
	}
	return url.Parse(text)
}

// readPicture understands a link of a page if it leads to an icon.
func readPicture(values map[string]string, link *url.URL) (icon picture, ok bool) {
	icon.link = link
	kinds := strings.Fields(strings.ToLower(values["rel"]))
	if slices.Contains(kinds, "apple-touch-icon") || slices.Contains(kinds, "apple-touch-icon-precomposed") {
		icon.touch = 1
	} else if !slices.Contains(kinds, "icon") {
		return icon, false
	}
	if values["media"] != "" {
		icon.special = 1
	}
	for size := range strings.FieldsSeq(strings.ToLower(values["sizes"])) {
		width, _, _ := strings.Cut(size, "x")
		if pixels, err := strconv.Atoi(width); err == nil {
			icon.size = max(icon.size, pixels)
		}
	}
	switch drawing := "image/svg"; {
	case strings.HasPrefix(values["type"], drawing) || strings.HasPrefix(link.Opaque, drawing) || strings.EqualFold(path.Ext(link.Path), ".svg"):
		icon.size = enoughPixels
	case icon.size > 0:
	case icon.touch == 1:
		icon.size = touchIconSize
	default:
		icon.size = plainIconSize
	}
	return icon, true
}

// border keeps a website on the internet from sending MagiRack to devices at
// home. A website at home can use icons from everywhere.
type border struct {
	mu      sync.Mutex
	outside bool
	known   bool
}

func (b *border) dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := dialWith(ctx, &net.Dialer{Control: b.check}, network, address)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// The first one is the website that the owner has entered.
	if !b.known {
		b.known, b.outside = true, isOutside(conn.RemoteAddr().String())
	}
	return conn, nil
}

func (b *border) check(_, address string, _ syscall.RawConn) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.outside && !isOutside(address) {
		return errInside
	}
	return nil
}

func isOutside(address string) bool {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return false
	}
	ip := target.Addr().Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedNetwork.Contains(ip)
}
