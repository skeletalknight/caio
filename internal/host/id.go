package host

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"github.com/skeletalknight/caio/internal/config"
)

// ID tells machines apart. One machine can be reached over several ways and be called differently on each.
var ID = sync.OnceValue(func() string {
	name := "machine-id"
	if hostname, err := os.Hostname(); err == nil && runtime.GOOS == "linux" {
		name += "-" + hostname // see openSetPath
	}
	path := filepath.Join(config.StateDir(), name)
	body := bodyMark()
	// A new computer that has been set up from a copy of an old one must not pass for it.
	read := func() string {
		raw, _ := os.ReadFile(path)
		id, of, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
		if ValidID(id) && (of == body || of == "" || body == "") {
			return id
		}
		return ""
	}
	if id := read(); id != "" {
		return id
	}
	// Several processes can come here at once, and all have to get the same.
	if lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		defer lock.Close()
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) == nil {
			if id := read(); id != "" {
				return id
			}
		}
	}
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	id := hex.EncodeToString(raw)
	// Without a lock, as on some network disks, at least the first one wins, because a link never replaces a file.
	own := path + "-" + id
	if err := config.WriteFile(own, []byte(strings.TrimSpace(id+" "+body)+"\n")); err != nil {
		return id // it lasts as long as this process
	}
	defer os.Remove(own)
	if err := os.Link(own, path); err != nil {
		if id := read(); id != "" {
			return id
		}
		_ = os.Rename(own, path) // what is there is damaged, or belongs to another computer
	}
	return id
})

// bodyMark stands for the computer itself, if the system tells which one it is.
func bodyMark() string {
	var raw []byte
	if runtime.GOOS == "darwin" {
		out, _ := exec.Command("/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
		if _, rest, ok := strings.Cut(string(out), `"IOPlatformUUID" = "`); ok {
			uuid, _, _ := strings.Cut(rest, `"`)
			raw = []byte(uuid)
		}
	} else {
		raw, _ = os.ReadFile("/etc/machine-id")
	}
	if len(raw) == 0 {
		return ""
	}
	sum := sha256.Sum256(append([]byte("caio "), raw...))
	return hex.EncodeToString(sum[:8])
}

var validID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ValidID checks an id that another machine reports.
func ValidID(id string) bool { return validID.MatchString(id) }

func randomID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
