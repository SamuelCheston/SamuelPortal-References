package refsync

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func PublishPack(root, destination string) (Manifest, error) {
	if err := os.MkdirAll(destination, 0755); err != nil {
		return Manifest{}, err
	}
	temporary, err := os.MkdirTemp(destination, ".publish-")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(temporary)
	pack := filepath.Join(temporary, "pack")
	manifest, err := Pack(root, pack, false)
	if err != nil {
		return Manifest{}, err
	}
	version := filepath.Join(destination, manifest.ContentVersion)
	if _, err := os.Stat(version); errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(pack, version); err != nil {
			// Another publisher may have installed these same immutable bytes.
			if info, verify := os.Stat(version); verify != nil || !info.IsDir() {
				return Manifest{}, err
			}
		}
	} else if err != nil {
		return Manifest{}, err
	}
	latest := filepath.Join(destination, "latest")
	if info, err := os.Lstat(latest); err == nil && info.Mode()&os.ModeSymlink == 0 {
		return Manifest{}, fmt.Errorf("reference path %s is not a symlink", latest)
	}
	link := filepath.Join(temporary, "latest")
	if err := os.Symlink(manifest.ContentVersion, link); err != nil {
		return Manifest{}, err
	}
	return manifest, os.Rename(link, latest)
}
