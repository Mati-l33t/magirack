package alerts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	mailPort = "587"
	// mailTimeout is longer than for other services, because some mail servers
	// let new visitors wait before they say hello.
	mailTimeout = 30 * time.Second
	// longestSaid is how much of an explanation of a mail server is shown.
	longestSaid = 160
)

var email = service{
	name:  "The mail server",
	place: func(target Target) string { return target.To },
	check: checkEmail,
	send:  sendEmail,
}

func checkEmail(_ context.Context, _ *Sender, target *Target) error {
	to, err := mail.ParseAddress(target.To)
	if err != nil {
		return errors.New("the address that gets the messages is not a complete email address")
	}
	target.To = to.Address

	host, port, err := net.SplitHostPort(target.Address)
	if err != nil {
		host, port = strings.Trim(target.Address, "[]"), mailPort
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil || host == "" || strings.ContainsAny(host, "/@: \t\r\n") && net.ParseIP(host) == nil {
		return errors.New("this is not the name of a mail server. It looks like smtp.example.com")
	}
	target.Address = net.JoinHostPort(host, port)

	switch {
	case target.User == "" && target.Secret != "":
		return errors.New("the user name is missing")
	case target.User != "" && target.Secret == "":
		return errors.New("the password is missing")
	}

	if target.From == "" {
		// Most providers only let people send from their own address.
		target.From = target.User
		if !strings.Contains(target.User, "@") {
			target.From = target.To
		}
	}
	from, err := mail.ParseAddress(target.From)
	if err != nil {
		return errors.New("the address of the sender is not a complete email address")
	}
	target.From = from.Address
	return nil
}

func sendEmail(ctx context.Context, sender *Sender, target Target, message Message) error {
	content, err := message.email(target.From, target.To)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(target.Address)
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(ctx, mailTimeout)
	defer stop()
	var connection net.Conn
	if connection, err = new(net.Dialer).DialContext(ctx, "tcp", target.Address); err != nil {
		sender.log.Debug("sending an email", "error", err)
		return fmt.Errorf("there is no answer from %s on port %s", host, port)
	}
	defer connection.Close()
	defer context.AfterFunc(ctx, func() { connection.Close() })()

	// Without a password there is nothing to protect that would not also go
	// through without any encryption, and servers at home sign their own certificates.
	encryption := &tls.Config{ServerName: host, RootCAs: sender.roots, InsecureSkipVerify: target.User == ""}
	// Port 465 is encrypted from the start, and so are its relatives such as 2465.
	encrypted := strings.HasSuffix(port, "465")
	if encrypted {
		connection = tls.Client(connection, encryption)
	}
	client, err := smtp.NewClient(connection, host)
	if timeout := net.Error(nil); errors.As(err, &timeout) || errors.Is(err, io.EOF) || ctx.Err() != nil {
		return fmt.Errorf("the server does not answer like a mail server on port %s. Try port 465 or 587", port)
	}
	if err != nil {
		return mailProblem(host, err, "does not want to talk to MagiRack")
	}
	// Some servers refuse names that cannot be the name of a computer in the internet.
	if err := client.Hello(domain(target.From)); err != nil {
		return mailProblem(host, err, "does not want to talk to MagiRack")
	}
	if offered, _ := client.Extension("STARTTLS"); offered && !encrypted {
		if err := client.StartTLS(encryption); err != nil {
			return mailProblem(host, err, "cannot encrypt the connection")
		}
		encrypted = true
	}
	if target.User != "" {
		if !encrypted {
			return errors.New("the mail server does not encrypt the connection, so the password is not sent. Try port 465")
		}
		if err := signIn(client, host, target); err != nil {
			return err
		}
	}
	if err := client.Mail(target.From); err != nil {
		return mailProblem(host, err, "does not let you send from "+target.From)
	}
	if err := client.Rcpt(target.To); err != nil {
		return mailProblem(host, err, "does not send to "+target.To)
	}
	body, err := client.Data()
	if err == nil {
		_, err = body.Write(content)
		err = errors.Join(err, body.Close())
	}
	if err != nil {
		return mailProblem(host, err, "refuses the message")
	}
	// The message is already accepted, whatever comes now.
	client.Quit()
	return nil
}

func domain(address string) string {
	return address[strings.LastIndex(address, "@")+1:]
}

func signIn(client *smtp.Client, host string, target Target) error {
	_, offered := client.Extension("AUTH")
	methods := strings.Fields(strings.ToUpper(offered))
	var method smtp.Auth
	switch {
	case slices.Contains(methods, "PLAIN"):
		method = smtp.PlainAuth("", target.User, target.Secret, host)
	case slices.Contains(methods, "LOGIN"):
		method = &loginMethod{answers: []string{target.User, target.Secret}}
	default:
		return errors.New("the mail server does not accept a user name and a password on this port")
	}
	err := client.Auth(method)
	var refusal *textproto.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refusal) && strings.Contains(refusal.Msg, "5.7.139"):
		return errors.New("Microsoft does not accept a password for sending from this account. Send with another mail provider, messages can still go to your address there")
	case errors.As(err, &refusal) && refusal.Code >= 500:
		return errors.New("the mail server does not accept the user name and the password. Many providers want an app password instead of your normal one")
	default:
		return mailProblem(host, err, "does not accept the user name and the password")
	}
}

// loginMethod is the older way to sign in, the only one that some servers have.
// They ask for the name first and then for the password.
type loginMethod struct{ answers []string }

func (l *loginMethod) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, errors.New("the connection is not encrypted")
	}
	return "LOGIN", nil, nil
}

func (l *loginMethod) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if len(l.answers) == 0 {
		return nil, errors.New("the server asks for too much")
	}
	answer := l.answers[0]
	l.answers = l.answers[1:]
	return []byte(answer), nil
}

// mailProblem explains an error. The refusal tells what it means when the server
// said no, and what the server said is added to it.
func mailProblem(host string, err error, refusal string) error {
	var said *textproto.Error
	switch {
	case errors.As(err, &said) && said.Code < 500:
		return fmt.Errorf("the mail server cannot take messages at the moment: %s", clip(oneLine(said.Msg), longestSaid))
	case errors.As(err, &said):
		return fmt.Errorf("the mail server %s: %s", refusal, clip(oneLine(said.Msg), longestSaid))
	case strings.Contains(err.Error(), "certificate"):
		return fmt.Errorf("the certificate of %s is not trusted", host)
	case strings.Contains(err.Error(), "tls: "):
		return errors.New("the mail server does not use the encryption that belongs to this port. Try port 465 or 587")
	default:
		return errors.New("the mail server stopped answering")
	}
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
}

// page shows the message in the way that mail programs understand. Names of
// containers and websites are in it, so everything is escaped.
func (m Message) page() string {
	var lines, button string
	for line := range strings.SplitSeq(m.text(), "\n") {
		lines += `<p style="margin:0 0 6px;color:#44444d">` + html.EscapeString(line) + "</p>\n"
	}
	if link := m.address(); link != "" {
		button = `<p style="margin:22px 0 0"><a href="` + html.EscapeString(link) + `" style="display:inline-block;padding:10px 18px;` +
			`border-radius:8px;background:#1c1c21;color:#ffffff;font-size:15px;text-decoration:none">Open MagiRack</a></p>` + "\n"
	}
	title := html.EscapeString(m.title())
	return `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>` + title + `</title></head>
<body style="margin:0;padding:0;background:#f1f1f4">
<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background:#f1f1f4"><tr><td align="center" style="padding:28px 14px">
<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:560px;background:#ffffff;border-radius:12px;border-top:5px solid ` + fmt.Sprintf("#%06x", m.color()) + `"><tr>
<td style="padding:24px 28px 28px;font-family:-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#1c1c21;font-size:16px;line-height:1.5">
<p style="margin:0 0 10px;color:#6d6d78;font-size:13px">MagiRack</p>
<h1 style="margin:0 0 10px;font-size:21px;line-height:1.3;font-weight:600">` + title + `</h1>
` + lines + button + `</td></tr></table>
</td></tr></table>
</body>
</html>
`
}

// email writes the message with its headers, as plain text and as a page.
func (m Message) email(from, to string) ([]byte, error) {
	text := m.title() + "\n\n" + m.text() + "\n"
	if link := m.address(); link != "" {
		text += "\n" + link + "\n"
	}

	var content bytes.Buffer
	parts := multipart.NewWriter(&content)
	header := [][2]string{
		{"From", (&mail.Address{Name: "MagiRack", Address: from}).String()},
		{"To", (&mail.Address{Address: to}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", m.title())},
		{"Date", m.At.In(m.zone).Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + domain(from) + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "multipart/alternative; boundary=" + parts.Boundary()},
	}
	if m.level() == levelFailed {
		header = append(header, [2]string{"X-Priority", "1"}, [2]string{"Importance", "high"})
	}
	for _, line := range header {
		content.WriteString(line[0] + ": " + line[1] + "\r\n")
	}
	content.WriteString("\r\n")
	for _, part := range [][2]string{{"text/plain", text}, {"text/html", m.page()}} {
		writer, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type": {part[0] + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		encoder := quotedprintable.NewWriter(writer)
		encoder.Write([]byte(part[1]))
		if err := encoder.Close(); err != nil {
			return nil, err
		}
	}
	err := parts.Close()
	return content.Bytes(), err
}
