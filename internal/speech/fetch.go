package speech

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// File is something to fetch. Its checksum is part of caio, so it does not matter which server or mirror it comes from.
type File struct {
	Name string
	Size int64
	from string // the directory it is in
	sum  string
}

const (
	hub    = "https://huggingface.co"
	models = "/ggerganov/whisper.cpp/resolve/main/"
	build  = "b5907" // version 1.9.6
	builds = "https://github.com/ggml-org/whisper.cpp/releases/download/" + build + "/"
)

// Models are the ones that can be chosen by name. The smaller one is for machines without a graphics card that is fast at
// this, where the other would take longer than somebody waits.
var Models = map[string]File{
	"turbo": {"ggml-large-v3-turbo-q5_0.bin", 574041195, models, "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2"},
	"small": {"ggml-small-q5_1.bin", 190085487, models, "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb"},
}

// voices tells voices from noise.
var voices = File{"ggml-silero-v6.2.0.bin", 885098, "/ggml-org/whisper-vad/resolve/main/", "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987"}

// programs are the official builds, which exist for Linux only.
var programs = map[string]File{
	"linux/amd64": {"whisper-bin-ubuntu-x64.tar.gz", 10413708, builds, "a6199027fe5b4239c84171d2bca4c0ff44ec86a515494d5a39b237b212d429bd"},
	"linux/arm64": {"whisper-bin-ubuntu-arm64.tar.gz", 4623550, builds, "da2e86ac058e1db0281167355428665b82c0d92e4506d186a3894bec55ceefef"},
}

// Suited is the model for this machine.
func Suited() string {
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		return "turbo"
	}
	return "small"
}

func modelPath(model string) string {
	if f, ok := Models[model]; ok {
		return f.path()
	}
	return model
}

func (f File) path() string { return filepath.Join(Dir(), f.Name) }

// URL follows HF_ENDPOINT, which the tools of Hugging Face use for mirrors as well.
func (f File) URL() string {
	if strings.HasPrefix(f.from, "https://") {
		return f.from + f.Name
	}
	return strings.TrimSuffix(cmp.Or(os.Getenv("HF_ENDPOINT"), hub), "/") + f.from + f.Name
}

// Missing lists what a model needs and is not there yet.
func Missing(model string) []File {
	var files []File
	for _, f := range []File{voices, Models[model]} {
		if f.Name != "" && f.check(f.path()) != nil {
			files = append(files, f)
		}
	}
	return files
}

// Build is the program for this system, if there is one to fetch.
func Build() (File, bool) {
	f, ok := programs[runtime.GOOS+"/"+runtime.GOARCH]
	return f, ok
}

// release is the directory of the program that Install has unpacked.
func release() string { return filepath.Join(Dir(), "whisper-"+build) }

// Install fetches the official build and unpacks it.
func Install(progress func(done int64)) error {
	f, ok := Build()
	if !ok {
		return errors.New("there is no build of whisper.cpp for this system")
	}
	if err := f.Fetch(progress); err != nil {
		return err
	}
	defer os.Remove(f.path())
	dir := release() + ".new"
	_ = os.RemoveAll(dir)
	if err := unpack(f.path(), dir); err != nil {
		return err
	}
	if out, err := run(10*time.Second, filepath.Join(dir, "whisper-cli"), "--help"); err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("the official build of whisper.cpp does not run on this system: %s", last(out, err))
	}
	_ = os.RemoveAll(release())
	return os.Rename(dir, release())
}

// unpack takes the program, its libraries and the licence out of an archive whose files are all in one directory.
func unpack(archive, dir string) error {
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer in.Close()
	plain, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for files := tar.NewReader(plain); ; {
		head, err := files.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Base(head.Name)
		if name != "whisper-cli" && name != "LICENSE" && !strings.HasPrefix(name, "lib") {
			continue
		}
		switch to := filepath.Join(dir, name); head.Typeflag {
		case tar.TypeSymlink:
			err = os.Symlink(path.Base(head.Linkname), to)
		case tar.TypeReg:
			var out *os.File
			if out, err = os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o700); err == nil {
				_, err = io.Copy(out, files)
				err = errors.Join(err, out.Close())
			}
		}
		if err != nil {
			return err
		}
	}
}

// Fetch downloads the file unless it is there. What an earlier attempt has left is continued.
func (f File) Fetch(progress func(done int64)) error {
	if f.check(f.path()) == nil {
		return nil
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	part := f.path() + ".part"
	var err error
	for try, before := 0, int64(-1); try < 5; try++ {
		if err = f.more(part, progress); err == nil {
			break
		}
		if info, e := os.Stat(part); e == nil && info.Size() > before { // as long as something arrives
			try, before = 0, info.Size()
		}
		if answer := (*refusal)(nil); errors.As(err, &answer) {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		return fmt.Errorf("cannot download %s: %w", f.URL(), err)
	}
	if err := f.check(part); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("%s: %w", f.URL(), err)
	}
	return os.Rename(part, f.path())
}

// refusal is an answer that will be the same the next time.
type refusal struct{ status string }

func (r *refusal) Error() string { return r.status }

var client = http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
	TLSHandshakeTimeout:   15 * time.Second,
	ResponseHeaderTimeout: 30 * time.Second,
}}

// stall is how long a connection may deliver nothing.
const stall = 30 * time.Second

// more appends the rest of the file to what is there.
func (f File) more(part string, progress func(done int64)) error {
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	info, err := out.Stat()
	if err != nil {
		return err
	}
	done := info.Size()
	if done == f.Size {
		return nil
	}
	if done > f.Size {
		if err := out.Truncate(0); err != nil {
			return err
		}
		done = 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL(), nil)
	if err != nil {
		return err
	}
	ask.Header.Set("User-Agent", "caio")
	if done > 0 {
		ask.Header.Set("Range", fmt.Sprintf("bytes=%d-", done))
	}
	answer, err := client.Do(ask)
	if wrapped := (*url.Error)(nil); errors.As(err, &wrapped) {
		return wrapped.Err // the address is part of the message anyway
	}
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	switch {
	case answer.StatusCode == http.StatusPartialContent:
	case answer.StatusCode == http.StatusOK: // the server starts again
		if err := out.Truncate(0); err != nil {
			return err
		}
		done = 0
	case answer.StatusCode >= 500:
		return errors.New(answer.Status)
	default:
		return &refusal{answer.Status}
	}
	watch := time.AfterFunc(stall, cancel)
	defer watch.Stop()
	for buffer := make([]byte, 256<<10); ; {
		n, err := answer.Body.Read(buffer)
		if _, e := out.Write(buffer[:n]); e != nil {
			return &refusal{e.Error()} // a full disk does not get better
		}
		done += int64(n)
		if done > f.Size {
			return &refusal{"the file is larger than expected"}
		}
		watch.Reset(stall)
		progress(done)
		if err == io.EOF {
			if done < f.Size {
				return io.ErrUnexpectedEOF
			}
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// check compares a file with what it should be.
func (f File) check(path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, in); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != f.sum {
		return errors.New("the file is not the expected one")
	}
	return nil
}

// Homebrew is the path of brew, or empty.
func Homebrew() string { return find("brew") }

// Brew installs whisper.cpp with Homebrew, whose output the user sees.
func Brew() error {
	c := exec.Command(Homebrew(), "install", "whisper-cpp")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}
