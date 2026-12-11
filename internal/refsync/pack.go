package refsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

type Artifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	FormatVersion  int        `json:"formatVersion"`
	ContentVersion string     `json:"contentVersion"`
	Files          []Artifact `json:"files"`
}

func Pack(root, destination string, canonicalOnly bool) (Manifest, error) {
	destination, err := filepath.Abs(destination)
	if err != nil {
		return Manifest{}, err
	}
	if _, err := os.Lstat(destination); !errors.Is(err, fs.ErrNotExist) {
		return Manifest{}, fmt.Errorf("destination already exists or cannot be accessed: %s", destination)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return Manifest{}, err
	}
	temporary, err := os.MkdirTemp(filepath.Dir(destination), ".reference-pack-")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(temporary)
	if err := os.Chmod(temporary, 0755); err != nil {
		return Manifest{}, err
	}
	source := os.DirFS(root)
	generated := filepath.Join(root, filepath.FromSlash(generatedPath))
	if _, err := os.Stat(generated); err == nil && !canonicalOnly {
		lock, err := os.OpenFile(filepath.Join(generated, ".sync.lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return Manifest{}, err
		}
		defer lock.Close()
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
			return Manifest{}, fmt.Errorf("reference sync is writing the material: %w", err)
		}
	}
	var files []string
	for _, directory := range []string{"content/config", "content/references", generatedPath} {
		if directory == generatedPath {
			if _, err := os.Stat(generated); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				return Manifest{}, err
			}
		}
		err := fs.WalkDir(os.DirFS(filepath.Join(root, filepath.FromSlash(directory))), ".", func(relative string, entry fs.DirEntry, err error) error {
			if relative == "generated" && directory == "content/references" {
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			path := directory + "/" + relative
			if err != nil || entry.IsDir() {
				return err
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			inGenerated := strings.HasPrefix(path, "content/references/generated/")
			switch {
			case path == "content/config/projects.json":
			case inGenerated && canonicalOnly && strings.HasSuffix(path, ".en.md"):
			case inGenerated && canonicalOnly:
				return nil
			case strings.HasSuffix(path, ".md") || strings.HasSuffix(path, "/.sync-state.json"):
			default:
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			return Manifest{}, err
		}
	}
	slices.Sort(files)
	if !slices.Contains(files, "content/config/projects.json") {
		return Manifest{}, errors.New("reference pack requires content/config/projects.json")
	}
	manifest := Manifest{FormatVersion: 1}
	aggregate := sha256.New()
	for _, path := range files {
		raw, err := fs.ReadFile(source, path)
		if err != nil {
			return Manifest{}, err
		}
		hash := sha256.Sum256(raw)
		manifest.Files = append(manifest.Files, Artifact{path, hex.EncodeToString(hash[:])})
		fmt.Fprintf(aggregate, "%s\x00%x\n", path, hash)
		if err := atomicFile(filepath.Join(temporary, filepath.FromSlash(path)), raw); err != nil {
			return Manifest{}, err
		}
	}
	manifest.ContentVersion = hex.EncodeToString(aggregate.Sum(nil))
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	if err := atomicFile(filepath.Join(temporary, "references-manifest.json"), append(data, '\n')); err != nil {
		return Manifest{}, err
	}
	return manifest, os.Rename(temporary, destination)
}

func atomicFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".sync-write-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(0644); err != nil {
		file.Close()
		return err
	}
	_, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
