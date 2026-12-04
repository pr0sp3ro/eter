package store

import (
	"errors"
	"os"
	"path/filepath"
)

// writeFileAtomic replaces a file through a rename, so a crash never leaves
// a truncated file behind.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)

	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		return err
	}

	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}

	_, writeErr := temp.Write(data)
	closeErr := temp.Close()

	err = errors.Join(writeErr, closeErr)
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}

	if err != nil {
		os.Remove(temp.Name())
	}

	return err
}
