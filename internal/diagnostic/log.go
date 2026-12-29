// Package diagnostic keeps a small history across restarts. A log.Logger
// serializes writes. The keyboard hook never writes to the log.
package diagnostic

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

const fileLimit = 1 << 20

func DefaultPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "MinecraftInputGuard")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "guard.log"), nil
}

type File struct {
	path string
	file *os.File
	size int64
}

func Open(path string) (*File, error) {
	f := &File{path: path}
	if err := f.open(); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *File) open() error {
	file, err := os.OpenFile(f.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return err
	}
	f.file, f.size = file, info.Size()
	return nil
}

func (f *File) Close() error {
	if f.file == nil {
		return nil
	}
	err := f.file.Close()
	f.file = nil
	return err
}

func (f *File) Write(p []byte) (int, error) {
	if len(p) > fileLimit {
		return 0, errors.New("diagnostic record exceeds file limit")
	}
	if f.file == nil {
		if err := f.open(); err != nil {
			return 0, err
		}
	}
	if f.size+int64(len(p)) > fileLimit {
		if err := f.Close(); err != nil {
			return 0, err
		}
		backup := f.path + ".1"
		if err := os.Rename(f.path, backup); err != nil {
			return 0, err
		}
		if f.size > fileLimit {
			if err := trimLegacyLog(backup, f.size); err != nil {
				return 0, err
			}
		}
		if err := f.open(); err != nil {
			return 0, err
		}
	}
	n, err := f.file.Write(p)
	f.size += int64(n)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

// Older releases appended indefinitely to a user-specified -log file. Keep
// its recent tail on the first rotation without reading the entire log.
func trimLegacyLog(path string, size int64) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	tail := make([]byte, fileLimit)
	if _, err := file.ReadAt(tail, size-fileLimit); err != nil {
		return err
	}
	if _, err := file.WriteAt(tail, 0); err != nil {
		return err
	}
	return file.Truncate(fileLimit)
}
