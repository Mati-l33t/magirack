package alerts

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/store"
)

// postOffice is a small mail server that remembers what it gets.
type postOffice struct {
	encryption *tls.Config
	// methods are the ways to sign in, or empty.
	methods string
	// plain leaves out the encryption.
	plain bool
	// refuse holds answers to commands that are not accepted.
	refuse map[string]string

	mu       sync.Mutex
	commands []string
	messages []string
}

// open returns the address and the certificates to trust.
func (p *postOffice) open(t *testing.T) (string, *x509.CertPool) {
	t.Helper()
	web := httptest.NewTLSServer(http.NotFoundHandler())
	web.Close()
	p.encryption = &tls.Config{Certificates: web.TLS.Certificates}
	trusted := x509.NewCertPool()
	trusted.AddCert(web.Certificate())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go p.serve(connection)
		}
	}()
	return listener.Addr().String(), trusted
}

func (p *postOffice) serve(connection net.Conn) {
	defer func() { connection.Close() }()
	reader := bufio.NewReader(connection)
	say := func(line string) { fmt.Fprint(connection, line+"\r\n") }
	encrypted := false
	say("220 test")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		p.mu.Lock()
		p.commands = append(p.commands, line)
		p.mu.Unlock()
		command, _, _ := strings.Cut(line, " ")
		if answer := p.refuse[command]; answer != "" {
			say(answer)
			continue
		}
		switch command {
		case "EHLO":
			say("250-test")
			if p.methods != "" {
				say("250-AUTH " + p.methods)
			}
			if !p.plain && !encrypted {
				say("250-STARTTLS")
			}
			say("250 8BITMIME")
		case "STARTTLS":
			say("220 go ahead")
			connection = tls.Server(connection, p.encryption)
			reader, encrypted = bufio.NewReader(connection), true
		case "AUTH":
			if line == "AUTH LOGIN" {
				for _, question := range []string{"VXNlcm5hbWU6", "UGFzc3dvcmQ6"} {
					say("334 " + question)
					answer, _ := reader.ReadString('\n')
					p.mu.Lock()
					p.commands = append(p.commands, strings.TrimSpace(answer))
					p.mu.Unlock()
				}
			}
			say("235 welcome")
		case "DATA":
			say("354 go on")
			var message strings.Builder
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" {
					break
				}
				message.WriteString(strings.TrimPrefix(line, "."))
			}
			p.mu.Lock()
			p.messages = append(p.messages, message.String())
			p.mu.Unlock()
			say("250 queued")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (p *postOffice) got(command string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Contains(p.commands, command)
}

func encoded(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

func TestEmailSignIn(t *testing.T) {
	for _, test := range []struct{ methods, command string }{
		{"PLAIN LOGIN", "AUTH PLAIN " + encoded("\x00me@example.com\x00secret")},
		{"LOGIN XOAUTH2", encoded("secret")},
	} {
		office := &postOffice{methods: test.methods}
		address, trusted := office.open(t)
		b := newBench(t)
		b.sender.targets, b.sender.roots = nil, trusted
		target := Target{Kind: "email", Address: address, User: "me@example.com", Secret: "secret", To: "Me <phone@example.org>"}
		if err := b.sender.Add(t.Context(), target, DefaultOptions); err != nil {
			t.Errorf("%s: %v", test.methods, err)
			continue
		}
		for _, command := range []string{"EHLO example.com", "STARTTLS", test.command, "MAIL FROM:<me@example.com> BODY=8BITMIME", "RCPT TO:<phone@example.org>"} {
			if !office.got(command) {
				t.Errorf("%s: %q is missing in %q", test.methods, command, office.commands)
			}
		}
		if got := b.sender.Targets()[0]; got.Place != "phone@example.org" || got.SentAt == nil {
			t.Errorf("target = %+v", got)
		}
	}
}

func TestEmailKeepsThePasswordSafe(t *testing.T) {
	try := func(office *postOffice, trust bool, user, secret string) error {
		address, trusted := office.open(t)
		b := newBench(t)
		b.sender.targets, b.sender.roots = nil, x509.NewCertPool()
		if trust {
			b.sender.roots = trusted
		}
		return b.sender.Add(t.Context(), Target{Kind: "email", Address: address, User: user, Secret: secret, To: "me@example.com"}, DefaultOptions)
	}
	for name, test := range map[string]struct {
		office *postOffice
		trust  bool
		want   string
	}{
		"no encryption":             {&postOffice{plain: true, methods: "PLAIN LOGIN"}, true, "does not encrypt"},
		"an unknown certificate":    {&postOffice{methods: "PLAIN"}, false, "is not trusted"},
		"only other ways":           {&postOffice{methods: "XOAUTH2"}, true, "does not accept a user name and a password on this port"},
		"a wrong password":          {&postOffice{methods: "PLAIN", refuse: map[string]string{"AUTH": "535 5.7.8 no"}}, true, "app password"},
		"a password at Microsoft":   {&postOffice{methods: "LOGIN", refuse: map[string]string{"AUTH": "535 5.7.139 basic authentication is disabled"}}, true, "Microsoft does not accept a password"},
		"another sender":            {&postOffice{methods: "PLAIN", refuse: map[string]string{"MAIL": "553 not yours"}}, true, "does not let you send from me@example.com: not yours"},
		"a receiver that is closed": {&postOffice{methods: "PLAIN", refuse: map[string]string{"RCPT": "550-no\r\n550 such user"}}, true, "does not send to me@example.com: no such user"},
		"a busy server":             {&postOffice{methods: "PLAIN", refuse: map[string]string{"RCPT": "451 come back later"}}, true, "cannot take messages at the moment: come back later"},
	} {
		err := try(test.office, test.trust, "me@example.com", "secret")
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error = %v, want %q", name, err, test.want)
		}
		said := strings.Join(test.office.commands, " ")
		if (name == "no encryption" || name == "an unknown certificate") && strings.Contains(said, "AUTH") {
			t.Errorf("%s: the password was sent", name)
		}
		if len(test.office.messages) > 0 {
			t.Errorf("%s: a message was sent", name)
		}
	}
	// Servers at home often need no password.
	for name, office := range map[string]*postOffice{"open": {plain: true}, "with its own certificate": {}} {
		if err := try(office, false, "", ""); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEmailFields(t *testing.T) {
	for _, test := range []struct {
		target              Target
		address, from, want string
	}{
		{Target{Address: "smtp.example.com", To: "a@b.c"}, "smtp.example.com:587", "a@b.c", ""},
		{Target{Address: "smtp.example.com:465", User: "key", Secret: "x", To: "a@b.c"}, "smtp.example.com:465", "a@b.c", ""},
		{Target{Address: "192.0.2.1:25", User: "u@v.w", Secret: "x", To: "a@b.c"}, "192.0.2.1:25", "u@v.w", ""},
		{Target{Address: "[2001:db8::1]", From: "Rack <r@v.w>", To: "a@b.c"}, "[2001:db8::1]:587", "r@v.w", ""},
		{Target{Address: "https://mail.example.com", To: "a@b.c"}, "", "", "smtp.example.com"},
		{Target{Address: "me@example.com", To: "a@b.c"}, "", "", "smtp.example.com"},
		{Target{Address: "", To: "a@b.c"}, "", "", "smtp.example.com"},
		{Target{Address: "m.example.com", To: "somebody"}, "", "", "gets the messages"},
		{Target{Address: "m.example.com", To: "a@b.c\r\nBcc: x@y.z"}, "", "", "gets the messages"},
		{Target{Address: "m.example.com", To: "a@b.c", From: "rack"}, "", "", "sender"},
		{Target{Address: "m.example.com", To: "a@b.c", User: "u"}, "", "", "password is missing"},
		{Target{Address: "m.example.com", To: "a@b.c", Secret: "u"}, "", "", "user name is missing"},
	} {
		target := test.target
		err := checkEmail(t.Context(), nil, &target)
		if test.want != "" {
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("%+v: error = %v", test.target, err)
			}
		} else if err != nil || target.Address != test.address || target.From != test.from {
			t.Errorf("%+v: %v, %s from %s", test.target, err, target.Address, target.From)
		}
	}
}

func TestEmailContent(t *testing.T) {
	at := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	alert := store.Alert{
		Device: "Käse\r\nBcc: other@example.com", Title: "<b>full</b> " + strings.Repeat("a long name, ", 100),
		Level: "failed", Page: "/server/1.pve", StartedAt: at.Unix(),
	}
	message := Message{Event: EventAlert, Alerts: []store.Alert{alert}, At: at, zone: time.UTC, link: "https://rack.example"}
	content, err := message.email("rack@example.com", "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(content), "\r\n") {
		if len(line) > 998 || strings.ContainsAny(line, "\r\n") {
			t.Errorf("a line is not possible in an email: %.80q", line)
		}
	}
	parsed, err := mail.ReadMessage(strings.NewReader(string(content)))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if parsed.Header.Get("Bcc") != "" || !strings.HasPrefix(subject, "Käse") || parsed.Header.Get("Importance") != "high" {
		t.Errorf("header = %v", parsed.Header)
	}
	if date, err := parsed.Header.Date(); err != nil || !date.Equal(at) {
		t.Errorf("date = %v, %v", date, err)
	}
	_, settings, _ := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	parts := multipart.NewReader(parsed.Body, settings["boundary"])
	var texts []string
	for {
		part, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(quotedprintable.NewReader(part))
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, string(text))
	}
	if len(texts) != 2 || !strings.Contains(texts[0], "https://rack.example/#/server/1.pve") || !strings.Contains(texts[0], "Since 12:00.") {
		t.Fatalf("texts = %q", texts)
	}
	if page := texts[1]; strings.Contains(page, "<b>") || !strings.Contains(page, "#e5484d") || !strings.Contains(page, `href="https://rack.example/#/server/1.pve"`) {
		t.Errorf("page = %s", page)
	}
}
