package host

import (
	"bytes"
	"cmp"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // the formats a small picture can be made of
	"image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/skeletalknight/caio/internal/codex"
	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
)

// A phone cannot open paths on a computer. So the files that a conversation is about come with it: the ones its text mentions
// and the ones the agent has shown, see the package show. A phone can fetch only what has been offered to it this way.

// kinds are what people look at, by the end of the name. Source code is left out: agents mention it all the time.
var kinds = map[string]string{
	"png": model.Picture, "jpg": model.Picture, "jpeg": model.Picture, "gif": model.Picture, "webp": model.Picture, "avif": model.Picture, "heic": model.Picture, "bmp": model.Picture,
	"pdf": model.PDF,
	"md":  model.Text, "markdown": model.Text, "txt": model.Text, "csv": model.Text, "tsv": model.Text, "log": model.Text,
	// A browser would run what is in the first ones.
	"html": model.Document, "htm": model.Document, "svg": model.Document,
	"doc": model.Document, "docx": model.Document, "xls": model.Document, "xlsx": model.Document, "ppt": model.Document, "pptx": model.Document,
	"epub": model.Document, "zip": model.Document, "mp4": model.Document, "mov": model.Document, "mp3": model.Document, "m4a": model.Document, "wav": model.Document,
}

func kindOf(path string) string {
	return kinds[strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))]
}

const (
	fileLimit     = 50 << 20
	filePiece     = 512 << 10
	filesPerEntry = 24
	filesListed   = 200
)

// mention finds what may be the name of a file: the target of a link, a piece of code, or a word.
var mention = func() *regexp.Regexp {
	ends := []string{}
	for end := range kinds {
		ends = append(ends, end)
	}
	slices.SortFunc(ends, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	end := `\.(?:` + strings.Join(ends, "|") + `)`
	return regexp.MustCompile(`(?i)\]\(<?([^()<>\n]+?` + end + `(?:[#:][^()<>\n]*)?)>?\)|` + "`([^`\n]+?" + end + "(?:[#:][^`\n]*)?)`" + `|([^\s` + "`" + `"'<>|()\[\]{}（）《》「」【】“”‘’，。；：、！？*]+` + end + `)(?:[^0-9A-Za-z_]|$)`)
}()

var lineNumber = regexp.MustCompile(`[#:][^/]*$`)

// fileFinder looks for the files of one conversation. What it has found it remembers, as the same names come again and again.
type fileFinder struct {
	dir   string // where the conversation is at home
	known map[string]foundFile
}

type foundFile struct {
	file model.File
	err  error
}

// mentioned returns the files a text is about, as far as they exist. dir is where the CLI was.
func (x *fileFinder) mentioned(text, dir string) []model.File {
	var out []model.File
	try := func(as, path string) bool {
		if as == "" || slices.ContainsFunc(out, func(f model.File) bool { return f.As == as }) {
			return true
		}
		f, err := x.find(path, dir)
		if err != nil {
			return false
		}
		f.As = as
		out = append(out, f)
		return true
	}
	for _, m := range mention.FindAllStringSubmatch(text, 200) {
		if len(out) >= filesPerEntry {
			break
		}
		if as := m[1] + m[2]; as != "" {
			if !try(as, as) {
				try(as, lineNumber.ReplaceAllString(as, ""))
			}
			continue
		}
		// Chinese leaves no space before a name, and a name can be Chinese itself: 已生成年度报告.pdf
		word := m[3]
		for n := 0; n < 40 && !try(word, word); n++ {
			cut := strings.IndexFunc(word, func(r rune) bool { return r > 0x2000 || r == ':' || r == '=' })
			if cut < 0 {
				break
			}
			if cut == 0 {
				_, cut = utf8.DecodeRuneInString(word)
			}
			word = word[cut:]
		}
	}
	return out
}

// find returns the file that a path written by an agent or the user means, if a phone can show it.
func (x *fileFinder) find(path, dir string) (model.File, error) {
	key := dir + "\x00" + path
	f, ok := x.known[key]
	if !ok {
		f.file, f.err = findFile(path, dir, x.dir)
		x.known[key] = f
	}
	return f.file, f.err
}

func findFile(path string, dirs ...string) (model.File, error) {
	path = strings.TrimSpace(path)
	if rest, ok := strings.CutPrefix(path, "file://"); ok {
		path = strings.TrimPrefix(rest, "localhost")
	} else if strings.Contains(path, "://") {
		return model.File{}, errors.New("this is no file")
	}
	err := errors.New("the path is not absolute")
	spellings := []string{path}
	if plain, e := url.PathUnescape(path); e == nil && plain != path { // in links, a space is written %20
		spellings = append(spellings, plain)
	}
	for _, path := range spellings {
		if path = expand(path); filepath.IsAbs(path) {
			var f model.File
			if f, err = offer(path); err == nil {
				return f, nil
			}
			continue
		}
		for _, dir := range dirs {
			if filepath.IsAbs(dir) {
				var f model.File
				if f, err = offer(filepath.Join(dir, path)); err == nil {
					return f, nil
				}
			}
		}
	}
	return model.File{}, err
}

// offer describes a file and signs it.
func offer(path string) (model.File, error) {
	kind := kindOf(path)
	if kind == "" {
		return model.File{}, errors.New("only pictures, PDFs and documents can be shown")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return model.File{}, fmt.Errorf("%s does not exist", path)
	}
	info, err := os.Stat(real)
	if err != nil {
		return model.File{}, err
	}
	if !info.Mode().IsRegular() || strings.HasPrefix(filepath.Base(real), ".") || kindOf(real) == "" {
		return model.File{}, fmt.Errorf("%s is no file that can be shown", path)
	}
	if info.Size() > fileLimit {
		return model.File{}, errors.New("the file is larger than 50 MB")
	}
	f := model.File{Path: real, Kind: kindOf(real), Size: info.Size(), Time: info.ModTime().UnixMilli()}
	if f.Key, err = fileKeyOf(real); err != nil {
		return model.File{}, err
	}
	if f.Kind == model.Picture && !inCloud(info) { // so that the page can keep its place free
		if in, err := os.Open(real); err == nil {
			if c, _, err := image.DecodeConfig(in); err == nil {
				f.Width, f.Height = c.Width, c.Height
			}
			in.Close()
		}
	}
	return f, nil
}

// Showable tells whether a phone could show a file that an agent names.
func Showable(path, dir string) error {
	_, err := findFile(path, dir)
	return err
}

// fileSecret stays on this machine. All processes of caio share it.
var fileSecret = sync.OnceValues(func() ([]byte, error) {
	path := filepath.Join(config.StateDir(), "files.key")
	if raw, err := os.ReadFile(path); err == nil && len(raw) == 32 {
		return raw, nil
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	if err := os.MkdirAll(config.StateDir(), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(config.StateDir(), ".files-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return nil, err
	}
	_ = os.Link(tmp.Name(), path) // another process may have been first, and then its secret counts
	raw, err = os.ReadFile(path)
	if err == nil && len(raw) != 32 {
		err = errors.New("the key for files is damaged")
	}
	return raw, err
})

func fileKeyOf(path string) (string, error) {
	secret, err := fileSecret()
	if err != nil {
		return "", err
	}
	sum := hmac.New(sha256.New, secret)
	sum.Write([]byte(path))
	return hex.EncodeToString(sum.Sum(nil)[:16]), nil
}

// FileRequest asks for a piece of a file that was offered, or for a small picture of it.
type FileRequest struct {
	Path string `json:"path"`
	Key  string `json:"key"`
	At   int64  `json:"at,omitempty"`
	// Small is the longer side in pixels.
	Small int `json:"small,omitempty"`
}

// FilePiece is a part of a file. All of it has arrived when at and the length of the data make up the size.
type FilePiece struct {
	Data []byte `json:"data"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

// File returns a piece of a file.
func (h *Host) File(r FileRequest) (FilePiece, error) {
	key, err := fileKeyOf(r.Path)
	if err != nil {
		return FilePiece{}, err
	}
	// The path may lead elsewhere by now.
	real, err := filepath.EvalSymlinks(r.Path)
	if !hmac.Equal([]byte(key), []byte(r.Key)) || err == nil && real != r.Path {
		return FilePiece{}, errors.New("this file was not offered")
	}
	if err != nil {
		return FilePiece{}, errors.New("this file is gone")
	}
	f, err := os.Open(real)
	if err != nil {
		return FilePiece{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return FilePiece{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > fileLimit || r.At < 0 {
		return FilePiece{}, errors.New("this file cannot be shown")
	}
	p := FilePiece{Size: info.Size(), Type: typeOf(real)}
	if r.Small > 0 {
		if small, err := smaller(f, min(max(r.Small, 64), 1600)); err == nil {
			return FilePiece{Data: small, Size: int64(len(small)), Type: "image/jpeg"}, nil
		} else if info.Size() > 2<<20 || kindOf(real) != model.Picture {
			return FilePiece{}, err
		}
	}
	p.Data = make([]byte, min(filePiece, max(0, p.Size-r.At)))
	if r.Small > 0 { // a format that this machine cannot read, but phones can
		p.Data = make([]byte, p.Size)
	}
	n, err := f.ReadAt(p.Data, r.At)
	if p.Data = p.Data[:n]; err != nil && err != io.EOF {
		return FilePiece{}, err
	}
	return p, nil
}

// typeOf says what a browser may take a file for: nothing that it would run.
func typeOf(path string) string {
	switch kindOf(path) {
	case model.Picture:
		end := strings.ToLower(filepath.Ext(path))
		if known := map[string]string{".avif": "image/avif", ".heic": "image/heic", ".bmp": "image/bmp", ".webp": "image/webp"}[end]; known != "" {
			return known
		}
		return mime.TypeByExtension(end)
	case model.PDF:
		return "application/pdf"
	case model.Text:
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

const pixelLimit = 60 << 20 // a larger picture would take too much memory

var shrinking = make(chan struct{}, 2)

// smaller makes a picture of a picture that is quick to send.
func smaller(f io.ReadSeeker, side int) ([]byte, error) {
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if c.Width <= 0 || c.Height <= 0 || c.Width > pixelLimit/c.Height {
		return nil, errors.New("the picture is too large")
	}
	shrinking <- struct{}{}
	defer func() { <-shrinking }()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	picture, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	width, height := c.Width, c.Height
	if longer := max(width, height); longer > side {
		width, height = max(1, width*side/longer), max(1, height*side/longer)
	}
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src) // JPEG knows nothing transparent
	draw.ApproxBiLinear.Scale(out, out.Bounds(), picture, picture.Bounds(), draw.Over, nil)
	var b bytes.Buffer
	err = jpeg.Encode(&b, out, &jpeg.Options{Quality: 84})
	return b.Bytes(), err
}

// filesOf begins to look for the files of a conversation.
func (h *Host) filesOf(cli model.CLI, id string) *fileFinder {
	x := &fileFinder{known: map[string]foundFile{}}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.history[cli] {
		if s.ID == id {
			x.dir = cmp.Or(s.Real, s.Dir)
		}
	}
	return x
}

// complete adds the files that the entries of a conversation are about.
func (x *fileFinder) complete(entries []model.Entry) {
	for i := range entries {
		switch e := &entries[i]; e.Kind {
		case model.FromUser, model.FromAgent:
			e.Files = x.mentioned(e.Text, e.Dir)
		case model.Shown:
			as := e.Files[0].As
			f, _ := x.find(as, e.Dir) // the page says so if it is gone
			f.As = as
			e.Files = []model.File{f}
		}
	}
}

// Files lists what a whole conversation is about, the last first.
func (h *Host) Files(cli model.CLI, id string) ([]model.File, error) {
	read, records := readEntries(cli), recordsOf(cli)
	if read == nil {
		return nil, fmt.Errorf("unknown CLI %q", cli)
	}
	out := []model.File{}
	if records.paths[id] == "" {
		return out, nil
	}
	x, last := h.filesOf(cli, id), map[string]int{} // the place of each file
	add := func(f model.File) {
		if f.Key == "" {
			return
		}
		f.As, last[f.Path] = "", len(out)
		out = append(out, f)
	}
	parts, _ := records.parts(id)
	for _, p := range parts {
		err := model.EachLine(p.Path, func(line []byte) bool {
			if p.Before > 0 && codex.Ordinal(line) >= p.Before {
				return false
			}
			var t model.Transcript
			records.read(line, &t)
			for _, path := range t.Files {
				if f, err := x.find(path, ""); err == nil {
					add(f)
				}
			}
			entries := read(line)
			x.complete(entries)
			for _, e := range entries {
				for _, f := range e.Files {
					add(f)
				}
			}
			return true
		})
		if err != nil {
			return nil, err
		}
	}
	at := -1
	out = slices.DeleteFunc(out, func(f model.File) bool { at++; return last[f.Path] != at })
	slices.Reverse(out)
	return out[:min(len(out), filesListed)], nil
}
