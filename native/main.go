package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
)

// The installer binds both sides of the bridge to one unpacked extension ID.
var extensionID string
var origin = "chrome-extension://" + extensionID + "/"

type request struct {
	Action, Config, Host string
	Sites                []string
	Warm                 bool
}
type result map[string]any
type app struct {
	store  string
	lookup func(string) (netip.Addr, error)
}

func send(v result) {
	buf, _ := json.Marshal(v)
	binary.Write(os.Stdout, binary.LittleEndian, uint32(len(buf)))
	os.Stdout.Write(buf)
}

func (a app) run(req request) error {
	site := siteFor(req.Host)
	if req.Action == "status" {
		exists, e := vault(a.store, "NL", 0, nil)
		if e != nil {
			return e
		}
		send(result{"site": site, "saved": exists != ""})
		return nil
	}
	switch req.Action {
	case "listen":
		return a.listen(req)
	case "import":
		if _, err := parse(req.Config); err != nil {
			return err
		}
		if _, err := vault(a.store, "NL", 2, []byte(req.Config)); err != nil {
			return err
		}
		send(result{"ok": true})
	case "forget":
		if _, err := vault(a.store, "NL", 3, nil); err != nil {
			return err
		}
		send(result{"ok": true})
	default:
		return errors.New("Unknown action.")
	}
	return nil
}

func readRequest() (request, error) {
	var req request
	var n uint32
	if binary.Read(os.Stdin, binary.LittleEndian, &n) != nil || n == 0 || n > 65536 {
		return req, io.EOF
	}
	b := make([]byte, n)
	defer clear(b)
	if _, e := io.ReadFull(os.Stdin, b); e != nil {
		return req, e
	}
	err := json.Unmarshal(b, &req)
	return req, err
}

func (a app) main() {
	if len(extensionID) != 32 || len(os.Args) < 2 || os.Args[1] != origin {
		return
	}
	req, e := readRequest()
	if e != nil {
		return
	}
	if err := a.run(req); err != nil {
		send(result{"error": err.Error()})
	}
}

func main() { app{service, resolve}.main() }
