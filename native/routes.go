package main

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/device"
)

// A single provider key must only drive one WireGuard session. All saved
// domains share it. Opening the listener alone does not bring up WireGuard.
type routes struct {
	mu      sync.Mutex
	app     app
	allowed map[string]bool
	live    map[*stream]string
	dev     *device.Device
	dial    dialFunc
	idle    *time.Timer
	retry   time.Time
}

type stream struct {
	net.Conn
	owner *routes
	once  sync.Once
}

func (c *stream) Close() error {
	c.once.Do(func() {
		c.Conn.Close()
		r := c.owner
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.live, c)
		r.releaseLater()
	})
	return nil
}

// Called with the mutex held. Close the device when the last connection has
// drained. Chrome can retain pooled connections for reuse across tabs.
func (r *routes) releaseLater() {
	if r.dev == nil || len(r.live) > 0 {
		return
	}
	if r.idle != nil {
		r.idle.Stop()
	}
	r.idle = time.AfterFunc(30*time.Second, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.live) == 0 && r.dev != nil {
			r.dev.Close()
			r.dev = nil
			r.dial = nil
		}
	})
}

func (r *routes) ensure() error {
	if r.dial != nil {
		return nil
	}
	if time.Now().Before(r.retry) {
		return errors.New("WireGuard is unavailable. Retry in 15 seconds.")
	}
	if hasSystemProxy() {
		return errors.New("A system proxy is active. Leave that proxy in control.")
	}
	raw, err := vault(r.app.store, "NL", 1, nil)
	if err != nil {
		return err
	}
	if raw == "" {
		return errors.New("Import your Netherlands profile first.")
	}
	c, err := parse(raw)
	if err != nil {
		return err
	}
	ep, err := r.app.lookup(c.host)
	if err != nil {
		return err
	}
	dev, stack, err := tunnel(c, ep)
	if err != nil {
		r.retry = time.Now().Add(15 * time.Second)
		return err
	}
	r.dev = dev
	r.dial = stack.DialContext
	r.releaseLater()
	return nil
}

func (r *routes) open(ctx context.Context, network, address string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	site := siteFor(host)
	r.mu.Lock()
	if site == "" || !r.allowed[site] {
		r.mu.Unlock()
		return nil, errors.New("site outside the saved list")
	}
	if err := r.ensure(); err != nil {
		r.mu.Unlock()
		return nil, err
	}
	dial := r.dial
	s := &stream{owner: r}
	r.live[s] = site
	r.mu.Unlock()
	conn, err := dial(ctx, network, address)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil || !r.allowed[site] {
		delete(r.live, s)
		r.releaseLater()
		if conn != nil {
			conn.Close()
		}
		if err == nil {
			err = errors.New("site removed")
		}
		return nil, err
	}
	s.Conn = conn
	return s, nil
}

func (r *routes) configure(req request) error {
	next := map[string]bool{}
	for _, site := range req.Sites {
		if site == "" || siteFor(site) != site {
			return errors.New("Invalid saved domain.")
		}
		next[site] = true
	}
	if len(next) == 0 {
		return errors.New("No saved domains.")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if req.Warm {
		if e := r.ensure(); e != nil {
			return e
		}
	}
	r.allowed = next
	for s, site := range r.live {
		if !next[site] && s.Conn != nil {
			go s.Close()
		}
	}
	return nil
}

func (a app) listen(req request) error {
	if hasSystemProxy() {
		return errors.New("A system proxy is active. Your settings are unchanged.")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return errors.New("Could not open the local listener.")
	}
	defer l.Close()
	r := &routes{app: a, live: map[*stream]string{}}
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.idle != nil {
			r.idle.Stop()
		}
		if r.dev != nil {
			r.dev.Close()
		}
	}()
	go serve(l, r.open)
	for req.Action == "listen" {
		if err := r.configure(req); err != nil {
			send(result{"error": err.Error()})
		} else {
			send(result{"port": l.Addr().(*net.TCPAddr).Port})
		}
		req, e = readRequest()
		if e != nil {
			return nil
		}
	}
	return nil
}
