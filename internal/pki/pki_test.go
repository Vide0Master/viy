package pki

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLoadOrCreateIsStable(t *testing.T) {
	dir := t.TempDir()
	_, first, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("fingerprint changed: %s != %s", first, second)
	}
	if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(first) {
		t.Fatalf("bad fingerprint %q", first)
	}
}

func handshake(t *testing.T, serverCert tls.Certificate, fingerprint string) error {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{serverCert}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.(*tls.Conn).Handshake()
	}()
	cfg, err := ClientConfig(fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	c, err := tls.Dial("tcp", ln.Addr().String(), cfg)
	if err != nil {
		return err
	}
	return c.Close()
}

func TestClientConfigPins(t *testing.T) {
	cert, fp, err := LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := handshake(t, cert, fp); err != nil {
		t.Fatalf("right fingerprint rejected: %v", err)
	}
	if err := handshake(t, cert, "sha256:"+strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong fingerprint accepted")
	}
	if err := handshake(t, cert, ""); err == nil {
		t.Fatal("self-signed certificate accepted without a fingerprint")
	}
}

func TestClientConfigRejectsMalformed(t *testing.T) {
	if _, err := ClientConfig("abc"); err == nil {
		t.Fatal("want error")
	}
}

func TestHalfMissingPairFails(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := LoadOrCreate(dir); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if err := os.Remove(filepath.Join(dir, "key.pem")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadOrCreate(dir); err == nil {
		t.Fatal("want error")
	}
	after, _ := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if string(before) != string(after) {
		t.Fatal("cert.pem was overwritten")
	}
}
