package host

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
)

// Upload is a piece of a file that a phone sends for a session. The CLI gets the path of the file, as if the user had
// dragged it into the terminal.
type Upload struct {
	ID   string `json:"id"` // chosen by the client, one for each file
	Name string `json:"name"`
	At   int64  `json:"at"` // where the piece belongs
	Data []byte `json:"data"`
}

const (
	uploadLimit = 50 << 20
	uploadsKept = 30 * 24 * time.Hour // conversations refer to them, but hardly after a month
)

var goodUpload = regexp.MustCompile(`^[0-9a-f]{8,32}$`)

func uploadsDir() string { return filepath.Join(config.StateDir(), "uploads") }

// Upload stores a piece and returns the path of the file. The same piece can come twice.
func (h *Host) Upload(u Upload) (string, error) {
	if !goodUpload.MatchString(u.ID) || u.At < 0 {
		return "", errors.New("bad upload")
	}
	if u.At+int64(len(u.Data)) > uploadLimit {
		return "", errors.New("the file is larger than 50 MB")
	}
	if u.At == 0 {
		clearUploads(time.Now())
	}
	dir := filepath.Join(uploadsDir(), u.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fileName(u.Name))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() < u.At {
		return "", errors.New("a piece of the file is missing")
	}
	if _, err := f.WriteAt(u.Data, u.At); err != nil {
		return "", err
	}
	return path, f.Close()
}

// fileName keeps the name readable without anything a shell or a CLI could take for something else.
func fileName(name string) string {
	name = strings.Trim(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._-", r) {
			return r
		}
		return '-'
	}, model.Clean(filepath.Base(name))), "-.")
	if r := []rune(name); len(r) > 60 {
		name = strings.TrimLeft(string(r[len(r)-60:]), "-.") // the end tells the kind
	}
	if name == "" {
		return "file"
	}
	return name
}

func clearUploads(now time.Time) {
	list, _ := os.ReadDir(uploadsDir())
	for _, d := range list {
		if info, err := d.Info(); err == nil && goodUpload.MatchString(d.Name()) && now.Sub(info.ModTime()) > uploadsKept {
			_ = os.RemoveAll(filepath.Join(uploadsDir(), d.Name()))
		}
	}
}

// uploaded checks that files are ones that Upload has stored.
func uploaded(files []string) error {
	if slices.ContainsFunc(files, func(f string) bool {
		rest, ok := strings.CutPrefix(f, uploadsDir()+"/")
		id, name, _ := strings.Cut(rest, "/")
		info, err := os.Lstat(f)
		return !ok || !goodUpload.MatchString(id) || fileName(name) != name || err != nil || !info.Mode().IsRegular()
	}) {
		return errors.New("this file has not been sent")
	}
	return nil
}
