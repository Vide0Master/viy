package mailer

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// smtpServer accepts one plain conversation and hands over everything it heard.
func smtpServer(t *testing.T) (db.Mail, <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	heard := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var all strings.Builder
		in := bufio.NewReader(c)
		say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
		say("220 test")
		for data := false; ; {
			line, err := in.ReadString('\n')
			if err != nil {
				break
			}
			all.WriteString(line)
			switch {
			case data:
				if line == ".\r\n" {
					data = false
					say("250 queued")
				}
			case strings.HasPrefix(line, "EHLO"):
				say("250-test\r\n250 AUTH PLAIN")
			case strings.HasPrefix(line, "AUTH"):
				say("235 ok")
			case strings.HasPrefix(line, "DATA"):
				data = true
				say("354 go")
			case strings.HasPrefix(line, "QUIT"):
				say("221 bye")
				heard <- all.String()
				return
			default:
				say("250 ok")
			}
		}
	}()
	host, port, _ := net.SplitHostPort(l.Addr().String())
	n, _ := strconv.Atoi(port)
	return db.Mail{Server: host, Port: n, Security: "none", Login: "viy", Password: "pw", From: "Viy <viy@example.com>"}, heard
}

func TestSend(t *testing.T) {
	settings, heard := smtpServer(t)
	if err := Send(context.Background(), settings, "owner@example.org", "Пароль", "строка one\nsecond"); err != nil {
		t.Fatal(err)
	}
	var got string
	select {
	case got = <-heard:
	case <-time.After(5 * time.Second):
		t.Fatal("no conversation")
	}
	for _, want := range []string{"MAIL FROM:<viy@example.com>", "RCPT TO:<owner@example.org>", "To: <owner@example.org>",
		"Subject: =?utf-8?", base64.StdEncoding.EncodeToString([]byte("\x00viy\x00pw")),
		base64.StdEncoding.EncodeToString([]byte("строка one\r\nsecond"))} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestSendRefusesToDowngrade(t *testing.T) {
	settings, _ := smtpServer(t)
	settings.Security = "starttls"
	if err := Send(context.Background(), settings, "a@b.cd", "s", "b"); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatal(err)
	}
}

func TestSendRefusesBadAddresses(t *testing.T) {
	settings, _ := smtpServer(t)
	for _, to := range []string{"", "a@b.cd\r\nBcc: x@y.z", "not an address"} {
		if Send(context.Background(), settings, to, "s", "b") == nil {
			t.Errorf("accepted %q", to)
		}
	}
}

const ispdb = `<?xml version="1.0"?><clientConfig version="1.1"><emailProvider id="p">
	<incomingServer type="imap"><hostname>imap.provider.net</hostname><port>993</port><socketType>SSL</socketType></incomingServer>
	<outgoingServer type="smtp"><hostname>plain.provider.net</hostname><port>25</port><socketType>plain</socketType></outgoingServer>
	<outgoingServer type="smtp"><hostname>smtp.provider.net</hostname><port>587</port><socketType>STARTTLS</socketType><username>%EMAILLOCALPART%</username></outgoingServer>
	</emailProvider></clientConfig>`

// offline is a detector that finds nothing and remembers where it looked.
func offline(asked *[]string) Detector {
	return Detector{
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			*asked = append(*asked, url)
			return nil, errors.New("not found")
		},
		SRV:  func(context.Context, string, string) (string, int, bool) { return "", 0, false },
		MX:   func(context.Context, string) []string { return nil },
		Open: func(context.Context, string) bool { return false },
	}
}

func detect(t *testing.T, d Detector, email string) (Found, bool) {
	t.Helper()
	found, ok, err := d.Detect(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return found, ok
}

func TestDetectFromMozilla(t *testing.T) {
	var asked []string
	d := offline(&asked)
	d.Fetch = func(_ context.Context, url string) ([]byte, error) {
		asked = append(asked, url)
		if url == "https://autoconfig.thunderbird.net/v1.1/example.com" {
			return []byte(ispdb), nil
		}
		return nil, errors.New("not found")
	}
	found, ok := detect(t, d, "Jo.Doe@Example.com")
	if !ok || found != (Found{Server: "smtp.provider.net", Port: 587, Security: "starttls", Login: "Jo.Doe", Source: "thunderbird"}) {
		t.Fatalf("%+v %v", found, asked)
	}
	// Nobody is told the whole address.
	for _, url := range asked {
		if strings.Contains(strings.ToLower(url), "jo.doe") {
			t.Fatal(url)
		}
	}
}

func TestDetectFallsBack(t *testing.T) {
	var asked []string
	d := offline(&asked)
	if found, ok := detect(t, d, "a@example.com"); ok {
		t.Fatalf("%+v", found)
	}
	d.Open = func(_ context.Context, addr string) bool { return addr == "mail.example.com:587" }
	if found, ok := detect(t, d, "a@example.com"); !ok || found.Server != "mail.example.com" || found.Security != "starttls" || found.Source != "ports" {
		t.Fatalf("%+v", found)
	}
	d.MX = func(context.Context, string) []string { return []string{"mx1.hoster.net."} }
	d.Fetch = func(_ context.Context, url string) ([]byte, error) {
		if url == "https://autoconfig.thunderbird.net/v1.1/hoster.net" {
			return []byte(ispdb), nil
		}
		return nil, errors.New("not found")
	}
	if found, ok := detect(t, d, "a@example.com"); !ok || found.Source != "mx" || found.Server != "smtp.provider.net" {
		t.Fatalf("%+v", found)
	}
	d.SRV = func(_ context.Context, service, domain string) (string, int, bool) {
		return "submit.example.com.", 465, service == "submissions" && domain == "example.com"
	}
	if found, ok := detect(t, d, "a@example.com"); !ok || found != (Found{Server: "submit.example.com", Port: 465, Security: "tls", Login: "a@example.com", Source: "srv"}) {
		t.Fatalf("%+v", found)
	}
}

func TestDetectRefusesStrangeAddresses(t *testing.T) {
	var asked []string
	for _, email := range []string{"", "a", "a@", "a@localhost", "a@127.0.0.1", "a@exa mple.com", "a@example.com/x", "a@[::1]"} {
		if _, _, err := offline(&asked).Detect(context.Background(), email); err == nil {
			t.Errorf("accepted %q", email)
		}
	}
	if len(asked) != 0 {
		t.Fatal(asked)
	}
}
