// Package scan finds git repositories on disk.
package scan

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
)

var errNotFolder = errors.New("not a folder")

// Repositories returns, sorted, the folders at or under root that hold a `.git` entry.
func Repositories(root string) ([]string, error) {
	// A link given as the starting folder is wanted; links found inside it are not followed.
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", root, err)
	}

	found := search{root: resolvedRoot}
	if err := filepath.WalkDir(resolvedRoot, found.visit); err != nil {
		return nil, fmt.Errorf("scan %s: %w", root, err)
	}

	slices.Sort(found.repositories)

	return found.repositories, nil
}

type search struct {
	root         string
	repositories []string
}

func (s *search) visit(path string, entry fs.DirEntry, walkError error) error {
	if walkError != nil {
		return s.skipUnavailable(path, walkError)
	}

	if path == s.root {
		return requireFolder(entry)
	}

	if entry.Name() == ".git" {
		return s.record(path, entry)
	}

	if entry.IsDir() && entry.Name() == "node_modules" {
		return fs.SkipDir
	}

	return nil
}

// Only entries below the root may be skipped: without the root there is no result to give.
// Temporary folders often vanish during a scan, so they are skipped like forbidden ones.
func (s *search) skipUnavailable(path string, walkError error) error {
	if path == s.root {
		return walkError
	}

	if errors.Is(walkError, fs.ErrPermission) || errors.Is(walkError, fs.ErrNotExist) {
		return nil
	}

	return walkError
}

// A `.git` file marks worktrees and submodules, and git also accepts a `.git` link.
// The link is not followed: leaving out a repository in silence is the worse mistake.
func (s *search) record(path string, marker fs.DirEntry) error {
	isLink := marker.Type()&fs.ModeSymlink != 0
	if !marker.IsDir() && !marker.Type().IsRegular() && !isLink {
		return nil
	}

	s.repositories = append(s.repositories, filepath.Dir(path))

	// SkipDir on anything but a folder would also skip the entries next to it.
	if marker.IsDir() {
		return fs.SkipDir
	}

	return nil
}

func requireFolder(root fs.DirEntry) error {
	if !root.IsDir() {
		return errNotFolder
	}

	return nil
}
