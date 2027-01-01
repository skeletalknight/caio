package main

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/remote"
	"github.com/skeletalknight/caio/internal/ui"
)

func machine(cfg config.Config, program string, args []string) error {
	switch {
	case len(args) == 0:
		for _, m := range cfg.Machines {
			fmt.Println(m)
		}
		return nil
	case len(args) == 2 && args[0] == "add":
		name := args[1]
		if !remote.GoodDestination(name) {
			return fmt.Errorf("%q is not an SSH destination", name)
		}
		if slices.Contains(cfg.Machines, name) {
			return nil
		}
		m := &remote.SSH{Destination: name, Program: program}
		began := time.Now()
		if err := m.Check(); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := config.EditMachines(func(list []string) []string {
			if slices.Contains(list, name) {
				return list
			}
			return append(list, name)
		}); err != nil {
			return err
		}
		fmt.Printf("%s ok (%.1f s)\n", name, time.Since(began).Seconds())
		fmt.Println(ui.UpdateHint())
		return nil
	case len(args) == 2 && (args[0] == "rm" || args[0] == "remove"):
		if !slices.Contains(cfg.Machines, args[1]) {
			return fmt.Errorf("%s is not in the list", args[1])
		}
		if err := config.EditMachines(func(list []string) []string {
			return slices.DeleteFunc(list, func(m string) bool { return m == args[1] })
		}); err != nil {
			return err
		}
		fmt.Println(ui.UpdateHint())
		return nil
	}
	return errors.New("usage: caio machine [add|rm <ssh destination>]")
}

// share makes this machine available on another one.
func share(h *host.Host, cfg config.Config, program string, args []string) error {
	action := ""
	if len(args) > 0 {
		action = args[0]
	}
	mode := config.Full
	if i := slices.Index(args, "--watch"); i > 0 {
		mode, args = config.Watch, slices.Delete(args, i, i+1)
	}
	switch {
	case len(args) == 0:
		if err := remote.StartSharing(cfg, program); err != nil {
			return err
		}
		ui.Shares(cfg)
		return nil
	case len(args) == 2 && action == "add":
		to := args[1]
		if !remote.GoodDestination(to) {
			return fmt.Errorf("%q is not an SSH destination", to)
		}
		if err := (&remote.SSH{Destination: to, Program: program}).Check(); err != nil {
			return fmt.Errorf("%s: %w", to, err)
		}
		if err := config.EditShare(func(m map[string]string) { m[to] = mode }); err != nil {
			return err
		}
		if old := cfg.Share[to]; old != "" && old != mode { // the running process ends when it sees the change
			for range 50 {
				if !remote.Shared(to).Running {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if err := remote.StartSharing(cfg, program); err != nil {
			return err
		}
		for range 100 { // the first connection
			if s := remote.Shared(to); s.Running && s.PID != 0 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		ui.Shares(cfg)
		if cfg.Web != nil && cfg.Web.Through == to {
			ui.SharedWithRelay(to)
		}
		return nil
	case len(args) == 2 && (action == "rm" || action == "remove"):
		if cfg.Share[args[1]] == "" {
			return fmt.Errorf("%s is not in the list", args[1])
		}
		if err := config.EditShare(func(m map[string]string) { delete(m, args[1]) }); err != nil {
			return err
		}
		for range 50 { // the process that shares sees the change
			if !remote.Shared(args[1]).Running {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		// Otherwise it would seem to be away only for a while there, and phones would go on showing its sessions.
		ui.Left(args[1], (&remote.SSH{Destination: args[1], Program: program}).Leave(host.ID()))
		return nil
	case len(args) == 2 && action == "run":
		n := remote.NewNode(h, program)
		n.Watch = cfg.Share[args[1]] == config.Watch
		return n.Share(args[1])
	}
	return errors.New("usage: caio share [add|rm <ssh destination>] [--watch]")
}
