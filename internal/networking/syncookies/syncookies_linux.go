//go:build linux

package syncookies

import (
	"io/fs"
	"os"
)

func systemFS() (fs.FS, error) { return os.DirFS("/proc/sys"), nil }
