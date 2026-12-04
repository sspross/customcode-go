package outpostconfig

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
)

const firstNumberedAside = 2

func linkConfigDir(linkPath, configDir string, h harness.Harness) error {
	info, err := os.Lstat(linkPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0:
		if resolveToTheSamePlace(linkPath, configDir) {
			return nil
		}
	default:
		if info.IsDir() {
			if err := adoptMachineLocalState(linkPath, configDir, h); err != nil {
				return fmt.Errorf("adopt the Machine-local state: %w", err)
			}
		}
		if err := os.Rename(linkPath, unusedAsidePath(linkPath)); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(linkPath), configDirPermissions); err != nil {
		return err
	}
	staging := filepath.Join(filepath.Dir(linkPath), "."+stagingName(filepath.Base(linkPath)))
	if err := os.Symlink(configDir, staging); err != nil {
		return err
	}
	if err := os.Rename(staging, linkPath); err != nil {
		_ = os.Remove(staging)
		return err
	}
	return nil
}

func resolveToTheSamePlace(linkPath, configDir string) bool {
	resolvedLink, err := filepath.EvalSymlinks(linkPath)
	if err != nil {
		return false
	}
	resolvedConfigDir, err := filepath.EvalSymlinks(configDir)
	return err == nil && resolvedLink == resolvedConfigDir
}

func unusedAsidePath(taken string) string {
	aside := taken + outpostpath.AsideSuffix
	for number := firstNumberedAside; ; number++ {
		if _, err := os.Lstat(aside); errors.Is(err, fs.ErrNotExist) {
			return aside
		}
		aside = taken + outpostpath.AsideSuffix + "." + strconv.Itoa(number)
	}
}

func adoptMachineLocalState(sourceDir, configDir string, h harness.Harness) error {
	root, err := os.OpenRoot(configDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return filepath.WalkDir(sourceDir, func(source string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		isLink := entry.Type()&fs.ModeSymlink != 0
		if !isLink && !entry.Type().IsRegular() {
			return nil
		}
		inSource, err := filepath.Rel(sourceDir, source)
		if err != nil {
			return err
		}
		relative := filepath.ToSlash(inSource)
		if !configpath.IsMachineLocalFor(h, relative) {
			return nil
		}
		if _, err := root.Lstat(relative); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if parent := path.Dir(relative); parent != "." {
			if err := root.MkdirAll(parent, configDirPermissions); err != nil {
				return err
			}
		}
		if isLink {
			destination, err := os.Readlink(source)
			if err != nil {
				return err
			}
			return root.Symlink(destination, relative)
		}
		return adoptFile(root, source, relative)
	})
}

func adoptFile(root *os.Root, source, relative string) (err error) {
	from, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	info, err := from.Stat()
	if err != nil {
		return err
	}
	staging := stagingName(relative)
	defer func() {
		if err != nil {
			_ = root.Remove(staging)
		}
	}()
	to, err := root.OpenFile(staging, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(to, from); err != nil {
		_ = to.Close()
		return err
	}
	if err := to.Close(); err != nil {
		return err
	}
	if err := root.Chmod(staging, info.Mode().Perm()); err != nil {
		return err
	}
	if err := root.Chtimes(staging, info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	return root.Rename(staging, relative)
}
