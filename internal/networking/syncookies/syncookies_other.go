//go:build !linux

package syncookies

import "io/fs"

func systemFS() (fs.FS, error) { return nil, ErrUnsupported }
