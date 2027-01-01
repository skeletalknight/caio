package host

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func expand(dir string) string {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		return filepath.Join(homeDir(), strings.TrimPrefix(dir, "~"))
	}
	return dir
}

func homeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

// rank puts a directory whose name has been typed in full before those that only begin like it.
func rank(name, typed string) int {
	switch {
	case name == typed:
		return 0
	case strings.EqualFold(name, typed):
		return 1
	}
	return 2
}

// Directories lists the subdirectories a typed path could continue with, for completion.
func Directories(typed string) []string {
	path := expand(typed)
	if strings.HasSuffix(typed, "/") && !strings.HasSuffix(path, "/") {
		path += "/"
	}
	parent, prefix := filepath.Split(path)
	if parent == "" {
		parent = homeDir()
	}
	items, err := os.ReadDir(parent)
	slices.SortStableFunc(items, func(a, b os.DirEntry) int { return cmp.Compare(rank(a.Name(), prefix), rank(b.Name(), prefix)) })
	var out []string
	// Enter takes the first one, which is what has been typed, also if the directory above it cannot be listed.
	if dir := filepath.Join(parent, prefix); (prefix == "" || err != nil) && isDir(dir) {
		out = append(out, dir)
	}
	for _, it := range items {
		if !strings.HasPrefix(strings.ToLower(it.Name()), strings.ToLower(prefix)) || strings.HasPrefix(it.Name(), ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		if info, err := os.Stat(filepath.Join(parent, it.Name())); err == nil && info.IsDir() {
			out = append(out, filepath.Join(parent, it.Name()))
		}
		if len(out) == 50 {
			break
		}
	}
	return out
}
