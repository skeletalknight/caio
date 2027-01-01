package remote

import (
	"os/exec"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
)

// Machine is one computer that has sessions.
type Machine interface {
	Name() string // SSH destination, or "" for this machine
	// Watch calls update after every change until stop is closed. A nil snapshot means that the machine cannot be
	// reached; problem then says why.
	Watch(stop <-chan struct{}, update func(snap *model.Snapshot, problem string))
	Open(host.OpenRequest) (host.Opened, error)
	Stop(name string) error
	// Console returns the session of a shell in a directory, which Attach can show; see host.Console.
	Console(dir string, leave bool) (name string, err error)
	Rename(cli model.CLI, id, session, name string) error
	View(view, name string) error
	Directories(typed string) ([]string, error)
	// Handover writes a document, in English or else in Chinese, from which another CLI can go on.
	Handover(cli model.CLI, id string, english bool) (path string, err error)
	// Search looks for a text in the messages of all conversations. A new search ends the one before.
	Search(query string) ([]host.Hit, error)
	Forget(cli model.CLI, id string) error
	// Timeline, Screen and Act are for clients that are no terminals; see host.Screen.
	Timeline(host.TimelineRequest) (host.Timeline, error)
	Screen(name string) (host.Screen, error)
	Act(host.Action) (host.Screen, error)
	// Recognise turns speech into text, if the machine can; see model.Snapshot.
	Recognise(host.Speech) (string, error)
	// Files lists what a conversation is about, and File returns a piece of such a file.
	Files(cli model.CLI, id string) ([]model.File, error)
	File(host.FileRequest) (host.FilePiece, error)
	// Upload stores a piece of a file for a session.
	Upload(host.Upload) (path string, err error)
	// Attach is the command that shows a session in a terminal and registers it as a view.
	Attach(view string, s model.Session) (*exec.Cmd, error)
}

// Local is the machine caio runs on.
type Local struct {
	*host.Host
	Node *Node
}

func (Local) Name() string { return "" }

func (l Local) Watch(stop <-chan struct{}, update func(*model.Snapshot, string)) {
	l.Node.poll(stop, func(s model.Snapshot) { update(&s, "") })
}

func (l Local) Directories(typed string) ([]string, error) { return host.Directories(typed), nil }

func (Local) Attach(view string, s model.Session) (*exec.Cmd, error) {
	script, err := host.AttachScript(view, s)
	return exec.Command("sh", "-c", script), err
}
