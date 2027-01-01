package host

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/skeletalknight/caio/internal/model"
)

// People do not work in single directories but on subjects, and a subject is mostly a folder in the home directory or on a
// cloud drive, with everything below it. One group for each directory would be a long list of groups with one session.
//
// So a session belongs to the outermost folder below such a place. A folder that is mainly a collection of repositories,
// like ~/code, is no subject itself, and each repository is one. Elsewhere, as on the data disk of a server, it is the
// outermost directory that has been used.

// projects remembers which folder each directory belongs to. Looking is quick, but not on a disk that does not answer.
// folder is what a directory comes to.
type folder struct{ real, project string }

type projects struct {
	mu    sync.Mutex
	known map[string]folder // by directory
	count map[string]int    // what known was made from
	at    time.Time
	busy  bool
}

const (
	projectsEvery = 5 * time.Minute // somebody may have created a repository
	projectsWait  = 300 * time.Millisecond
)

// assign fills in the project of each session.
func (h *Host) assign(sessions []model.Session) {
	count := map[string]int{}
	for _, s := range sessions {
		count[s.Dir]++
	}
	p := &h.projects
	p.mu.Lock()
	same := maps.EqualFunc(count, p.count, func(a, b int) bool { return true })
	if !p.busy && (!same || time.Since(p.at) > projectsEvery) {
		p.busy = true
		done := make(chan struct{})
		first := p.known == nil
		go func() {
			known := findProjects(count, homeDir(), h.Scratch(), clouds(homeDir()))
			p.mu.Lock()
			p.known, p.count, p.at, p.busy = known, count, time.Now(), false
			p.mu.Unlock()
			close(done)
		}()
		p.mu.Unlock()
		wait := projectsWait
		if !first {
			wait /= 6 // the list is there already, and a new directory can follow a second later
		}
		select {
		case <-done:
		case <-time.After(wait):
		}
		p.mu.Lock()
	}
	defer p.mu.Unlock()
	for i := range sessions {
		s := &sessions[i]
		at := p.known[s.Dir]
		if s.Project = at.project; at.real != s.Dir {
			s.Real = at.real
		}
	}
}

// Scratch is the directory for questions that belong to no other one, without links, so that it has only one name.
func (h *Host) Scratch() string { return h.scratch() }

// clouds lists the folders that drives like OneDrive and iCloud keep on a Mac.
func clouds(home string) []string {
	list, _ := filepath.Glob(filepath.Join(home, "Library/CloudStorage/*"))
	return append(list, filepath.Join(home, "Library/Mobile Documents/com~apple~CloudDocs"))
}

func findProjects(count map[string]int, home, scratch string, clouds []string) map[string]folder {
	home, scratch = resolve(home), resolve(scratch)
	roots := []string{home}
	for _, c := range clouds {
		roots = append(roots, resolve(c))
	}
	slices.SortFunc(roots, func(a, b string) int { return cmp.Compare(len(b), len(a)) }) // the innermost first

	type found struct{ dir, top, repo string }
	places := map[string]found{}
	var outside []string
	for dir := range count {
		p := found{dir: resolve(dir)}
		if temporary(p.dir, home, scratch) {
			places[dir] = found{dir: p.dir, top: model.Scratch}
			continue
		}
		stop := "/"
		for _, r := range roots {
			if p.dir == r {
				p.top, stop = r, r
				break
			}
			if below(p.dir, r) {
				name, _, _ := strings.Cut(p.dir[len(r)+1:], "/")
				p.top, stop = filepath.Join(r, name), r
				break
			}
		}
		if p.top == "" {
			outside = append(outside, p.dir)
		}
		p.repo = repository(p.dir, stop)
		places[dir] = p
	}
	slices.SortFunc(outside, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	total, inside := map[string]int{}, map[string]int{} // of each folder: its sessions, and those in repositories below it
	for dir, p := range places {
		if p.top == "" {
			p.top = outside[slices.IndexFunc(outside, func(o string) bool { return o == p.dir || below(p.dir, o) })]
			places[dir] = p
		}
		total[p.top] += count[dir]
		if p.repo != "" && p.repo != p.top {
			inside[p.top] += count[dir]
		}
	}
	out, same := map[string]folder{}, map[[2]uint64]string{}
	for _, dir := range slices.Sorted(maps.Keys(places)) {
		p := places[dir]
		project := p.top
		if p.repo != "" && below(p.repo, p.top) && 2*inside[p.top] > total[p.top] {
			project = p.repo
		}
		// macOS accepts several spellings of a name with accents, and also upper for lower case.
		var st syscall.Stat_t
		if project != model.Scratch && syscall.Stat(project, &st) == nil {
			id := [2]uint64{uint64(st.Dev), uint64(st.Ino)}
			if same[id] == "" {
				same[id] = project
			}
			project = same[id]
		}
		out[dir] = folder{p.dir, project}
	}
	return out
}

func below(dir, above string) bool { return strings.HasPrefix(dir, strings.TrimSuffix(above, "/")+"/") }

// temporary tells whether a directory says nothing about what is done there.
func temporary(dir, home, scratch string) bool {
	if dir == "" || dir == "/" || dir == home || dir == scratch || below(dir, scratch) {
		return true
	}
	if below(dir, home) {
		return false
	}
	return slices.ContainsFunc([]string{"/tmp", "/private/tmp", "/var/folders", "/private/var/folders"}, func(t string) bool { return dir == t || below(dir, t) })
}

// resolve follows links, also for a directory that is gone, whose parent may still be there.
func resolve(dir string) string {
	if !strings.HasPrefix(dir, "/") {
		return ""
	}
	dir = filepath.Clean(dir)
	for d, rest := dir, ""; d != "/"; d, rest = filepath.Dir(d), filepath.Join(filepath.Base(d), rest) {
		if real, err := filepath.EvalSymlinks(d); err == nil {
			return filepath.Join(real, rest)
		}
	}
	return dir
}

// repository is the root of the repository a directory is in, looked for below stop.
func repository(dir, stop string) string {
	for d := dir; below(d, stop); d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
	}
	return ""
}
