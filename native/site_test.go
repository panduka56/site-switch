package main

import (
	"context"
	"encoding/base64"
	socks "golang.org/x/net/proxy"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestDomain(t *testing.T) {
	for input, want := range map[string]string{
		"a.b.example.co.uk": "example.co.uk", "a.sample.github.io": "sample.github.io", "a.example.com.": "example.com", "example.com": "example.com",
		"com": "", "co.uk": "", "192.0.2.1": "", "home.local": "", "host.localhost": "", "home.lan": "", "*.example.com": "", "bad!.com": "", "x..com": "", "example.com\n": "", "a.com:443": "",
	} {
		if siteFor(input) != want {
			t.Errorf("invalid rule %q: %q", input, siteFor(input))
		}
	}
}

func TestConfig(t *testing.T) {
	x := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	raw := "[Interface]\nPrivateKey = " + x + "\nAddress = 10.10.0.2/32\nDNS = 10.10.0.1\n[Peer]\nPublicKey = " + x + "\nAllowedIPs = 0.0.0.0/0, ::/0\nEndpoint = endpoint.example:51820\n"
	if _, e := parse(raw); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"", raw + "PostUp=/bin/false", raw + "[Peer]", strings.Replace(raw, "0.0.0.0/0", "1.2.3.4/32", 1), strings.Replace(raw, x, "unknown", 1), strings.Replace(raw, "10.10.0.1", "", 1)} {
		if _, e := parse(v); e == nil {
			t.Fatal("invalid config accepted")
		}
	}
	for _, h := range []string{"127.0.0.1", "::1", "10.0.0.1"} {
		if _, e := resolve(h); e == nil {
			t.Fatal("accepted local endpoint")
		}
	}
}
func TestProxy(t *testing.T) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	r := &routes{live: map[*stream]string{}}
	if err := r.configure(request{Sites: []string{"example.com"}}); err != nil {
		t.Fatal(err)
	}
	r.dial = func(ctx context.Context, n, h string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { defer b.Close(); io.WriteString(b, h) }()
		return a, nil
	}
	go serve(l, r.open)
	s, e := socks.SOCKS5("tcp", l.Addr().String(), nil, &net.Dialer{Timeout: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	for _, target := range []string{"example.com:443", "www.example.com:80"} {
		c, e := s.Dial("tcp", target)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(c)
		c.Close()
		if string(b) != target {
			t.Fatal("unexpected destination")
		}
	}
	for _, host := range []string{"otherexample.com:443", "example.com.evil.org:443", "127.0.0.1:443", "other.com:80", "example.com:25"} {
		if c, e := s.Dial("tcp", host); e == nil {
			c.Close()
			t.Fatalf("unexpected dial %q", host)
		}
	}
}
