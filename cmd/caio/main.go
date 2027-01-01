// Command caio is one entry point for the sessions of several AI coding CLIs on several machines.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
	"github.com/skeletalknight/caio/internal/show"
	"github.com/skeletalknight/caio/internal/stay"
	"github.com/skeletalknight/caio/internal/ui"
	"github.com/skeletalknight/caio/internal/web"
)

// version is set by the build.
var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "caio:", ui.Translate(err))
		os.Exit(1)
	}
}

func run(args []string) error {
	command := ""
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	switch command {
	case "report":
		// agy waits for this command and shows its output, so it stays silent about its own problems.
		if len(args) == 1 {
			_ = host.Report(args[0], os.Stdin, os.Stdout)
		}
		return nil
	case "mcp": // for the agents, see internal/show
		return show.Serve(version, os.Stdin, os.Stdout)
	case "version", "--version", "-v":
		fmt.Println(version)
		return nil
	}
	cfg, err := config.Load()
	ui.SetLanguage(cfg.Language)
	if err != nil {
		return err
	}
	program, err := programPath()
	if err != nil {
		return err
	}
	h := host.New(version, program, cfg)
	switch command {
	case "":
		if cfg.Web != nil {
			_ = web.Ensure(program)
		}
		_ = stay.Starts(cfg, program)
		return ui.Run(cfg, h, program, "")
	case "ls":
		return list(h, args)
	case "new":
		return start(h, args)
	case "machine", "machines":
		return machine(cfg, program, args)
	case "share", "shares":
		return share(h, cfg, program, args)
	case "doctor":
		return ui.Doctor(h, cfg, program, version)
	case "help", "--help", "-h":
		fmt.Print(ui.Usage())
		return nil

	// The rest is started by caio itself.
	case "draft":
		if len(args) != 2 {
			return errors.New("draft is started by caio itself")
		}
		text, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		h.Draft(args[0], model.CLI(args[1]), string(text))
		return nil
	case "agent":
		go h.Refresh()
		return remote.NewNode(h, program).Handle(os.Stdin, os.Stdout)
	case "join":
		if len(args) != 2 {
			return errors.New("join is started by caio itself")
		}
		if cfg.Web != nil {
			_ = web.Ensure(program) // after a restart of the server this is what brings it back
		}
		return remote.Join(args[0], args[1], os.Stdin, os.Stdout)
	case "door":
		if len(args) != 1 {
			return errors.New("door is started by caio itself")
		}
		if cfg.Web != nil {
			_ = web.Ensure(program)
		}
		return remote.KeepDoor(args[0], os.Stdin, os.Stdout)
	case "background": // started with the computer, see internal/stay
		if cfg.Web != nil {
			err = web.Ensure(program)
		}
		return errors.Join(err, remote.StartSharing(cfg, program))
	case "page": // for publishing it, see docs/release.md
		if len(args) != 1 {
			return errors.New("usage: caio page <directory>")
		}
		return web.WriteDoor(args[0])
	case "leave":
		if len(args) != 1 {
			return errors.New("leave is started by caio itself")
		}
		return remote.Leave(args[0])
	case "web":
		return serveWeb(h, cfg, program)
	case "phone":
		return phone(cfg, program, args)
	case "speech":
		return recognise(cfg, args)
	case "terminal":
		if len(args) != 1 {
			return errors.New("the terminal is started by caio itself")
		}
		os.Exit(remote.Terminal(program, args[0]))
	case "sidebar":
		if len(args) == 0 {
			return errors.New("the sidebar is started by caio itself")
		}
		go h.Refresh()
		return ui.Sidebar(h, cfg, program, args)
	case "preview":
		if len(args) == 0 {
			return errors.New("the preview is started by caio itself")
		}
		return ui.Preview(args)
	case "switcher":
		if len(args) != 4 {
			return errors.New("the switcher is started by caio itself")
		}
		return ui.Switcher(cfg, args)
	case "welcome":
		return ui.Welcome(cfg, args)
	}
	if dir, ok := directory(command); ok && len(args) == 0 {
		return ui.Run(cfg, h, program, dir)
	}
	return fmt.Errorf("unknown command %q, see caio help", command)
}

// directory recognises what is a path and not a mistyped command.
func directory(arg string) (string, bool) {
	if arg != "." && arg != ".." && !strings.Contains(arg, "/") {
		return "", false
	}
	path, err := filepath.Abs(arg)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(path)
	return path, err == nil && info.IsDir()
}

// programPath is the path under which this binary stays available. Running sessions keep it, and the builds for other
// systems lie next to it.
func programPath() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path, nil
	}
	// On a remote machine the file name contains a checksum, and "caio" next to it always points to the latest one.
	stable := filepath.Join(filepath.Dir(real), "caio")
	if target, err := filepath.EvalSymlinks(stable); err == nil && target == real {
		real = stable
	}
	return stay.Lasting(real), nil
}
