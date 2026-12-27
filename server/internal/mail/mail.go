package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	netmail "net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"crypto/rand"
)

type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

const timeout = 12 * time.Second

func Open(rawURL, password, from string, log *slog.Logger) (Sender, error) {
	rawURL = strings.Join(strings.Fields(rawURL), "")
	if rawURL == "" {
		return nil, nil
	}
	if rawURL == "log:" {
		return logSender{log}, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("MAIL_URL is not a valid address")
	}
	if u.Scheme != "smtp" && u.Scheme != "smtps" && u.Scheme != "brevo" {
		return nil, fmt.Errorf("MAIL_URL starts with %q, use smtp, smtps or brevo", u.Scheme)
	}
	if from == "" && strings.Contains(u.User.Username(), "@") {
		from = "Rokad <" + u.User.Username() + ">"
	}
	sender, err := netmail.ParseAddress(from)
	if err != nil {
		return nil, errors.New("MAIL_FROM must look like Rokad <you@example.com>")
	}
	if u.Scheme != "brevo" {
		return newSMTP(u, password, sender)
	}
	key := u.Host
	if u.User != nil {
		key = u.User.Username()
	}
	if key == "" {
		key = password
	}
	if key == "" {
		return nil, errors.New("the key is missing, set MAIL_PASSWORD or write it as brevo://KEY")
	}
	return &Brevo{Key: key, From: sender, Endpoint: "https://api.brevo.com/v3/smtp/email", Client: &http.Client{Timeout: timeout}}, nil
}

type logSender struct{ log *slog.Logger }

func (l logSender) Send(_ context.Context, m Message) error {
	l.log.Info("mail not sent, printing it instead", "to", m.To, "subject", m.Subject, "text", m.Text)
	return nil
}

type SMTP struct {
	Addr     string
	Host     string
	From     *netmail.Address
	Auth     smtp.Auth
	Implicit bool
	Config   *tls.Config
}

func newSMTP(u *url.URL, password string, from *netmail.Address) (Sender, error) {
	host, port := u.Hostname(), u.Port()
	if host == "" {
		return nil, errors.New("MAIL_URL needs a host, as in smtp://user:pass@host:587")
	}
	implicit := u.Scheme == "smtps"
	if port == "" {
		port = "587"
		if implicit {
			port = "465"
		}
	}
	s := &SMTP{Addr: net.JoinHostPort(host, port), Host: host, From: from, Implicit: implicit, Config: &tls.Config{ServerName: host}}
	if u.User != nil {
		if password == "" {
			password, _ = u.User.Password()
		}
		if strings.HasSuffix(host, ".gmail.com") {
			password = strings.ToLower(strings.Join(strings.Fields(password), ""))
		}
		if password == "" {
			return nil, errors.New("the password of the mailbox is missing, set MAIL_PASSWORD")
		}
		s.Auth = smtp.PlainAuth("", u.User.Username(), password, host)
	}
	return s, nil
}

func (s *SMTP) Send(ctx context.Context, m Message) error {
	body, err := Build(s.From, m, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	if s.Implicit {
		conn = tls.Client(conn, s.Config)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok && !s.Implicit {
		if err := c.StartTLS(s.Config); err != nil {
			return err
		}
	}
	if s.Auth != nil {
		if err := c.Auth(s.Auth); err != nil {
			return err
		}
	}
	if err := c.Mail(s.From.Address); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func Build(from *netmail.Address, m Message, at time.Time) ([]byte, error) {
	to, err := netmail.ParseAddress(m.To)
	if err != nil {
		return nil, err
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		return nil, errors.New("subject must be one line")
	}
	id := make([]byte, 12)
	rand.Read(id)
	boundary := "rokad-" + base64.RawURLEncoding.EncodeToString(id)
	_, domain, _ := strings.Cut(from.Address, "@")
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nAuto-Submitted: auto-generated\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n",
		from.String(), to.String(), mime.QEncoding.Encode("utf-8", m.Subject), at.Format(time.RFC1123Z), base64.RawURLEncoding.EncodeToString(id), domain, boundary)
	for _, part := range []struct{ kind, body string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, part.kind)
		q := quotedprintable.NewWriter(&b)
		io.WriteString(q, part.body)
		q.Close()
		b.WriteString("\r\n")
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes(), nil
}

type Brevo struct {
	Key      string
	From     *netmail.Address
	Endpoint string
	Client   *http.Client
}

func (s *Brevo) Send(ctx context.Context, m Message) error {
	type person struct {
		Email string `json:"email"`
		Name  string `json:"name,omitempty"`
	}
	body, err := json.Marshal(map[string]any{
		"sender":      person{s.From.Address, s.From.Name},
		"to":          []person{{Email: m.To}},
		"subject":     m.Subject,
		"textContent": m.Text,
		"htmlContent": m.HTML,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", s.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("mail service answered %d: %s", res.StatusCode, bytes.TrimSpace(reply))
	}
	return nil
}
