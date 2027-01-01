package main

import (
	"cmp"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
	"github.com/skeletalknight/caio/internal/ui"
	"github.com/skeletalknight/caio/internal/web"
)

// serveWeb runs the page for phones in the foreground.
func serveWeb(h *host.Host, cfg config.Config, program string) error {
	if cfg.Web == nil {
		return errors.New("usage: caio phone [<ssh destination>] [--url https://...]")
	}
	return web.Serve(remote.NewNode(h, program), *cfg.Web)
}

// options are those of "caio phone".
type phoneOptions struct {
	url, page, listen, cert, key, lock, remove string
	autostart, awake                           string // on or off
	json, off, lan, devices, relay             bool
}

var phoneUsage = errors.New("usage: caio phone [<ssh destination>] [--url https://...] [--page https://...] [--listen address:port] [--cert file --key file] [--lock 10m|off] [--lan] [--devices] [--remove id] [--autostart on|off] [--awake on|off] [--off]")

// phone pairs a phone with this machine. With a destination, the phone reaches it through that server, which only passes on
// what it cannot read. What is set once stays.
func phone(cfg config.Config, program string, args []string) error {
	var o phoneOptions
	f := flag.NewFlagSet("phone", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	for name, to := range map[string]*string{"url": &o.url, "page": &o.page, "listen": &o.listen, "cert": &o.cert, "key": &o.key, "lock": &o.lock, "remove": &o.remove, "autostart": &o.autostart, "awake": &o.awake} {
		f.StringVar(to, name, "", "")
	}
	for name, to := range map[string]*bool{"json": &o.json, "off": &o.off, "lan": &o.lan, "devices": &o.devices, "relay": &o.relay} {
		f.BoolVar(to, name, false, "")
	}
	to := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		to, args = args[0], args[1:]
	}
	if err := f.Parse(args); err != nil || f.NArg() > 0 {
		return phoneUsage
	}
	o.url, o.page = strings.TrimSuffix(o.url, "/"), strings.TrimSuffix(o.page, "/")
	if err := o.check(); err != nil {
		return err
	}
	if o.autostart != "" || o.awake != "" {
		if f.NFlag() != btoi(o.autostart != "")+btoi(o.awake != "") || to != "" {
			return errors.New("--autostart and --awake are used alone")
		}
		return ui.Stay(program, o.autostart, o.awake)
	}
	if to != "" && !remote.GoodDestination(to) {
		return fmt.Errorf("%q is not an SSH destination", to)
	}
	through := cfg.Web != nil && cfg.Web.Through != "" && (to == "" || to == cfg.Web.Through)
	if (o.devices || o.remove != "" || o.off) && (to == "" || through) {
		return manage(o, to)
	}
	if o.devices || o.remove != "" || o.off { // of the page that the server provides for itself
		return manageThere(o, to, program)
	}
	switch {
	case o.relay:
		return relay(cfg, program, o)
	case to != "":
		i, err := askRelay(to, program, o.url)
		if err != nil {
			return err
		}
		o.url = cmp.Or(o.url, i.URL) // what the user says counts more than what the server says
	case through && o.url == "" && o.listen == "" && o.cert == "" && !o.lan: // the same way as before
		to, o.url = cfg.Web.Through, cfg.Web.URL
	case o.page != "":
		return errors.New("--page is for a phone that comes through a server, name it: caio phone <ssh destination> --page https://...")
	}
	if to != "" {
		return pairThrough(cfg, program, to, o)
	}
	return pairHere(cfg, program, o)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (o phoneOptions) check() error {
	for _, v := range []string{o.autostart, o.awake} {
		if v != "" && v != "on" && v != "off" {
			return phoneUsage
		}
	}
	if err := web.CheckLock(o.lock); err != nil {
		return err
	}
	if o.url != "" {
		if err := web.CheckURL(o.url); err != nil {
			return err
		}
	}
	if o.page != "" {
		return web.CheckPage(o.page)
	}
	return nil
}

// manage lists or removes the phones that are paired with this machine, or ends the page. to is how the user has named it.
func manage(o phoneOptions, to string) error {
	if o.off {
		if err := config.RemoveWeb(); err != nil {
			return err
		}
		if !o.json {
			fmt.Println(ui.PageOff())
		}
		return nil
	}
	if o.remove != "" {
		if err := web.Remove(o.remove); err != nil {
			return err
		}
	}
	if o.json {
		return json.NewEncoder(os.Stdout).Encode(web.Paired())
	}
	ui.ShowDevices(web.Paired(), to)
	return nil
}

// manageThere does the same on a server that provides the page for itself.
func manageThere(o phoneOptions, to, program string) error {
	args := []string{"--json"}
	if o.off {
		args = append(args, "--off")
	}
	if o.devices {
		args = append(args, "--devices")
	}
	if o.remove != "" {
		args = append(args, "--remove", o.remove)
	}
	out, err := (&remote.SSH{Destination: to, Program: program}).Output("phone", args...)
	if err != nil {
		return fmt.Errorf("%s: %w", to, err)
	}
	if o.off {
		fmt.Println(ui.PageOff())
		return nil
	}
	var devices []web.Device
	if err := json.Unmarshal([]byte(out), &devices); err != nil {
		return fmt.Errorf("%s answered: %s", to, model.Line(out, 200))
	}
	if o.json {
		fmt.Println(out)
		return nil
	}
	ui.ShowDevices(devices, to)
	return nil
}

// relay lets this server pass phones on. Another computer asks for it. If the server has a page of its own, it keeps it.
func relay(cfg config.Config, program string, o phoneOptions) error {
	err := config.EditWeb(func(w *config.Web) {
		if *w == (config.Web{}) || w.Through != "" {
			*w = config.Web{Relay: true}
		}
		w.URL, w.Listen = cmp.Or(o.url, w.URL), cmp.Or(o.listen, w.Listen)
	})
	if err != nil {
		return err
	}
	if cfg, err = config.Load(); err != nil {
		return err
	}
	i, err := web.Ready(*cfg.Web, program)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(i)
}

// askRelay prepares a server for passing phones on, and returns its address. The server is not trusted.
func askRelay(to, program, url string) (web.Invitation, error) {
	args := []string{"--relay", "--json"}
	if url != "" {
		args = append(args, "--url", url)
	}
	var i web.Invitation
	out, err := remote.Strict(to, program).Output("phone", args...)
	if err != nil {
		return i, fmt.Errorf("%s: %w", to, err)
	}
	if json.Unmarshal([]byte(out), &i) != nil || i.Check() != nil {
		return i, fmt.Errorf("%s answered: %s", to, model.Line(out, 200))
	}
	if i.URL == "" {
		return i, ui.NoAddress(to, i.Listen)
	}
	return i, nil
}

func pairThrough(cfg config.Config, program, to string, o phoneOptions) error {
	err := config.EditWeb(func(w *config.Web) {
		*w = config.Web{Through: to, URL: o.url, Page: cmp.Or(o.page, w.Page), Lock: cmp.Or(o.lock, w.Lock)}
	})
	if err != nil {
		return err
	}
	return invite(program, o, cfg.Share[to] != "")
}

func pairHere(cfg config.Config, program string, o phoneOptions) error {
	if o.lan {
		w, err := web.LAN()
		if err != nil {
			return err
		}
		o.url, o.listen, o.cert, o.key = w.URL, w.Listen, w.Cert, w.Key
	}
	if now := cmp.Or(cfg.Web, &config.Web{}); o.cert != "" || o.key != "" {
		// The page is served by a process that runs elsewhere, and a mistake would show only on the phone.
		for _, v := range []*string{&o.cert, &o.key} {
			if *v != "" {
				path, err := filepath.Abs(*v)
				if err != nil {
					return err
				}
				*v = path
			}
		}
		if _, err := tls.LoadX509KeyPair(cmp.Or(o.cert, now.Cert), cmp.Or(o.key, now.Key)); err != nil {
			return err
		}
	}
	err := config.EditWeb(func(w *config.Web) {
		if strings.HasSuffix(w.Cert, "/lan.crt") && !o.lan || w.Through != "" { // that was only a try, or another way
			*w = config.Web{}
		}
		w.Relay = false
		for _, v := range []struct {
			to    *string
			value string
		}{{&w.URL, o.url}, {&w.Listen, o.listen}, {&w.Cert, o.cert}, {&w.Key, o.key}, {&w.Lock, o.lock}} {
			if v.value != "" {
				*v.to = v.value
			}
		}
	})
	if err != nil {
		return err
	}
	return invite(program, o, false)
}

func invite(program string, o phoneOptions, shared bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	i, err := web.Start(*cfg.Web, program)
	if err != nil {
		return err
	}
	if o.json {
		return json.NewEncoder(os.Stdout).Encode(i)
	}
	ui.ShowInvitation(i, shared)
	if i.Through != "" {
		return ui.AskToStay(cfg, program)
	}
	return nil
}
