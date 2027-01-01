package host

import (
	"io/fs"
	"syscall"
)

// inCloud tells whether only the name of a file is here. Reading it would fetch it first, which can take long.
func inCloud(info fs.FileInfo) bool {
	const dataless = 0x40000000 // SF_DATALESS in sys/stat.h
	s, ok := info.Sys().(*syscall.Stat_t)
	return ok && s.Flags&dataless != 0
}
