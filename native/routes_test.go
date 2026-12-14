package main

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestSharedListener(t *testing.T) {
	r := &routes{live: map[*stream]string{}}
	dials := 0
	r.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		dials++
		a, b := net.Pipe()
		t.Cleanup(func() { b.Close() })
		return a, nil
	}
	if err := r.configure(request{Sites: []string{"example.co.uk", "other.test"}}); err != nil {
		t.Fatal(err)
	}
	if r.configure(request{Sites: []string{"co.uk"}}) == nil {
		t.Fatal("accepted a public suffix")
	}
	for _, addr := range []string{"example.co.uk.local:443", "otherexample.co.uk:443", "127.0.0.1:80", "foo.local:80"} {
		if _, e := r.open(context.Background(), "tcp", addr); e == nil {
			t.Fatal("unlisted host accepted")
		}
	}
	if dials != 0 {
		t.Fatal("unlisted host brought up tunnel")
	}
	first, e := r.open(context.Background(), "tcp", "a.example.co.uk:443")
	if e != nil {
		t.Fatal(e)
	}
	defer first.Close()
	other, e := r.open(context.Background(), "tcp", "other.test:80")
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	if e := r.configure(request{Sites: []string{"other.test"}}); e != nil {
		t.Fatal(e)
	}
	first.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := first.Read(make([]byte, 1)); err == nil {
		t.Fatal("removed connection still readable")
	} else if e, ok := err.(net.Error); ok && e.Timeout() {
		t.Fatal("removed connection still open")
	}
	if _, err := r.open(context.Background(), "tcp", "example.co.uk:443"); err == nil || dials != 2 {
		t.Fatal("removed domain still allowed")
	}
	if err := other.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal("unrelated connection closed")
	}
}

func TestRevokeWhileDialling(t *testing.T) {
	r := &routes{live: map[*stream]string{}}
	r.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if err := r.configure(request{Sites: []string{"other.test"}}); err != nil {
			t.Fatal(err)
		}
		a, b := net.Pipe()
		defer b.Close()
		return a, nil
	}
	if err := r.configure(request{Sites: []string{"example.test"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.open(context.Background(), "tcp", "example.test:443"); err == nil || len(r.live) != 0 {
		t.Fatal("retained a revoked stream")
	}
}
