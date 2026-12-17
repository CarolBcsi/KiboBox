// Package assets provides the local resources embedded in KogyokuBox.
package assets

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
)

//go:embed data heroes portraits equipment souls
var files embed.FS

func ReadFile(name string) ([]byte, error) {
	if raw, err := files.ReadFile(name); err == nil {
		return raw, nil
	}
	gz, err := files.ReadFile(name + ".gz")
	if err != nil {
		return nil, err
	}
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func Exists(name string) bool {
	if _, err := fs.Stat(files, name); err == nil {
		return true
	}
	_, err := fs.Stat(files, name+".gz")
	return err == nil
}

func ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(files, name)
}
