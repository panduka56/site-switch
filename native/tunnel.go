package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

type config struct {
	addresses, dns             []netip.Addr
	private, public, psk, host string
	port                       uint16
	mtu                        int
}

func key(s string) string {
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(data) != 32 || string(data) == string(make([]byte, 32)) {
		return ""
	}
	return hex.EncodeToString(data)
}

func parse(raw string) (*config, error) {
	invalid := errors.New("Choose a standard WireGuard .conf with one peer, an IPv4 address, DNS and a default IPv4 route.")
	if len(raw) > 32768 || strings.ContainsRune(raw, 0) {
		return nil, invalid
	}
	c := &config{mtu: 1280}
	section := ""
	peer, iface, v4, defaultRoute := false, false, false, false
	for _, line := range strings.Split(strings.TrimPrefix(raw, "\uFEFF"), "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			switch section {
			case "[interface]":
				if iface {
					return nil, invalid
				}
				iface = true
			case "[peer]":
				if peer {
					return nil, invalid
				}
				peer = true
			default:
				return nil, invalid
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, invalid
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch section + k {
		case "[interface]privatekey":
			c.private = key(v)
		case "[peer]publickey":
			c.public = key(v)
		case "[peer]presharedkey":
			c.psk = key(v)
			if c.psk == "" {
				return nil, invalid
			}
		case "[peer]endpoint":
			h, p, e := net.SplitHostPort(v)
			port, err := strconv.ParseUint(p, 10, 16)
			if e != nil || err != nil || port == 0 || h == "" {
				return nil, invalid
			}
			if a, err := netip.ParseAddr(h); err != nil {
				if !validName(strings.ToLower(h)) {
					return nil, invalid
				}
			} else if a.Zone() != "" {
				return nil, invalid
			}
			c.host = h
			c.port = uint16(port)
		case "[interface]address", "[interface]dns", "[peer]allowedips":
			for _, item := range strings.Split(v, ",") {
				item = strings.TrimSpace(item)
				if k == "allowedips" {
					if item == "0.0.0.0/0" {
						defaultRoute = true
					}
					continue
				}
				host, _, _ := strings.Cut(item, "/")
				a, e := netip.ParseAddr(host)
				if e != nil || a.Zone() != "" {
					return nil, invalid
				}
				if k == "address" {
					c.addresses = append(c.addresses, a)
					v4 = v4 || a.Is4()
				} else {
					c.dns = append(c.dns, a)
				}
			}
		case "[interface]mtu":
			m, err := strconv.Atoi(v)
			if err == nil && m >= 1280 && m <= 1420 {
				c.mtu = m
			}
		case "[interface]listenport", "[interface]table", "[peer]persistentkeepalive":
			// The local client manages its own bind, keepalives and routes.
		default:
			return nil, errors.New("Unsupported WireGuard option. Use the original provider file.")
		}
	}
	if c.private == "" || c.public == "" || !v4 || len(c.dns) == 0 || !defaultRoute || c.host == "" {
		return nil, invalid
	}
	return c, nil
}

func resolve(host string) (netip.Addr, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Only the WireGuard server itself is resolved by macOS.
	list, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	for _, a := range list {
		a = a.Unmap()
		if a.IsGlobalUnicast() && !a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a) {
			return a, nil
		}
	}
	return netip.Addr{}, errors.New("Could not resolve a public WireGuard server. Check the profile and your connection.")
}

func tunnel(c *config, endpoint netip.Addr) (*device.Device, *netstack.Net, error) {
	tun, n, err := netstack.CreateNetTUN(c.addresses, c.dns, c.mtu)
	failed := errors.New("Could not start WireGuard. Check the imported profile.")
	if err != nil {
		return nil, nil, failed
	}
	dev := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	cfg := fmt.Sprintf("private_key=%s\npublic_key=%s\nendpoint=%s\nallowed_ip=0.0.0.0/0\nallowed_ip=::/0\npersistent_keepalive_interval=25\n", c.private, c.public, netip.AddrPortFrom(endpoint, c.port))
	if c.psk != "" {
		cfg += "preshared_key=" + c.psk + "\n"
	}
	if dev.IpcSet(cfg) != nil || dev.Up() != nil {
		dev.Close()
		return nil, nil, failed
	}
	// Keepalive starts an authenticated handshake before Chrome changes its settings.
	for i := 0; i < 100; i++ {
		state, e := dev.IpcGet()
		if e != nil {
			break
		}
		if strings.Contains(state, "last_handshake_time_sec=") && !strings.Contains(state, "last_handshake_time_sec=0\n") {
			return dev, n, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	dev.Close()
	return nil, nil, errors.New("No WireGuard handshake. Check that the profile is current and your network allows WireGuard.")
}
