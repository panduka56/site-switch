package main

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
)

func validName(name string) bool {
	if len(name) > 253 || !strings.Contains(name, ".") || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
	}
	return true
}

func siteFor(host string) string {
	name := strings.ToLower(strings.TrimSuffix(host, "."))
	if !validName(name) {
		return ""
	}
	if _, e := netip.ParseAddr(name); e == nil {
		return ""
	}
	for _, s := range []string{".local", ".localhost", ".home.arpa", ".internal", ".lan", ".onion"} {
		if strings.HasSuffix(name, s) {
			return ""
		}
	}
	site, e := publicsuffix.EffectiveTLDPlusOne(name)
	if e != nil {
		return ""
	}
	return site
}

type dialFunc func(context.Context, string, string) (net.Conn, error)

// Only CONNECT by hostname is accepted. No host DNS, UDP or direct fallback.
func proxy(client net.Conn, dial dialFunc) {
	defer client.Close()
	client.SetDeadline(time.Now().Add(20 * time.Second))
	var b [256]byte
	read := func(n int) bool { _, e := io.ReadFull(client, b[:n]); return e == nil }
	if !read(2) || b[0] != 5 {
		return
	}
	count := int(b[1])
	if !read(count) {
		return
	}
	ok := false
	for _, m := range b[:count] {
		if m == 0 {
			ok = true
		}
	}
	if !ok {
		client.Write([]byte{5, 255})
		return
	}
	client.Write([]byte{5, 0})
	reply := func(code byte) { client.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0}) }
	if !read(5) || b[0] != 5 || b[1] != 1 || b[2] != 0 || b[3] != 3 {
		reply(8)
		return
	}
	length := int(b[4])
	if !read(length) {
		return
	}
	host := strings.ToLower(strings.TrimSuffix(string(b[:length]), "."))
	if !read(2) {
		return
	}
	port := int(binary.BigEndian.Uint16(b[:2]))
	// The persistent listener checks its live domain set at dial time.
	if !validName(host) || (port != 80 && port != 443) {
		reply(2)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
	remote, e := dial(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	cancel()
	if e != nil {
		reply(4)
		return
	}
	defer remote.Close()
	reply(0)
	client.SetDeadline(time.Time{})
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) { io.Copy(dst, src); done <- struct{}{} }
	go pipe(remote, client)
	go pipe(client, remote)
	<-done
}

func serve(l net.Listener, dial dialFunc) {
	slots := make(chan struct{}, 128)
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); proxy(c, dial) }()
		default:
			c.Close()
		}
	}
}
