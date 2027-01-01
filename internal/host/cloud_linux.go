package host

import "io/fs"

func inCloud(fs.FileInfo) bool { return false }
