package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/ui"
)

// list prints the sessions of this machine.
func list(h *host.Host, args []string) error {
	asJSON := slices.Contains(args, "--json")
	args = slices.DeleteFunc(args, func(a string) bool { return a == "--json" })
	words := strings.Fields(strings.ToLower(strings.Join(args, " ")))
	snap := h.Snapshot()
	snap.Sessions = slices.DeleteFunc(snap.Sessions, func(s model.Session) bool {
		text := strings.ToLower(strings.Join([]string{s.Title, s.Dir, s.Prompt, string(s.CLI), string(s.State)}, "\n"))
		return slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
	})
	if asJSON {
		if snap.Sessions == nil {
			snap.Sessions = []model.Session{} // an empty list and not null, for scripts
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(snap)
	}
	for _, s := range snap.Sessions {
		state := string(s.State)
		if s.State == model.Off {
			state = "-"
		}
		fmt.Printf("%-8s %-6s %s  %s  %s\n", state, s.CLI, s.Updated.Local().Format("01-02 15:04"), ui.Title(s), model.Clean(s.Dir))
	}
	for _, w := range snap.Warnings {
		fmt.Fprintln(os.Stderr, "caio:", w)
	}
	return nil
}

// start opens a session in the background. It appears in every open window.
func start(h *host.Host, args []string) error {
	if len(args) == 0 || len(args) > 2 {
		return errors.New("usage: caio new <claude|codex|agy> [directory]")
	}
	cli, ok := model.ParseCLI(args[0])
	if !ok {
		return fmt.Errorf("unknown CLI %q", args[0])
	}
	dir := "."
	if len(args) == 2 {
		dir = args[1]
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	opened, err := h.Open(host.OpenRequest{CLI: cli, Dir: dir})
	if err != nil {
		return err
	}
	fmt.Println(opened.Name)
	return nil
}
