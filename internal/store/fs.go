package store

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"

	"github.com/spf13/afero"
)

type FSStore struct {
	fs afero.Fs
	mu sync.RWMutex
}

func NewFSStore(fs afero.Fs) *FSStore {
	if fs == nil {
		fs = afero.NewOsFs()
	}
	return &FSStore{fs: fs}
}

func (s *FSStore) Read(_ context.Context, key string) ([]byte, error) {
	key, err := CleanKey(key)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := afero.ReadFile(s.fs, key)
	if err != nil {
		return nil, sanitizeFSError(err, key)
	}
	return data, nil
}

func (s *FSStore) Write(_ context.Context, key string, value []byte) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return sanitizeFSError(s.write(key, value), key)
}

func (s *FSStore) WriteAtomic(_ context.Context, key string, value []byte, mode fs.FileMode) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return sanitizeFSError(s.writeAtomic(key, value, mode), key)
}

func (s *FSStore) writeAtomic(key string, value []byte, mode fs.FileMode) error {
	dir := path.Dir(key)
	if err := s.fs.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := afero.TempFile(s.fs, dir, ".sandrone-settings-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	closed := false
	defer func() {
		if !closed {
			_ = temp.Close()
		}
		_ = s.fs.Remove(tempName)
	}()
	if err := s.fs.Chmod(tempName, mode); err != nil {
		return err
	}
	if _, err := temp.Write(value); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	closed = true
	if err := s.fs.Rename(tempName, key); err != nil {
		return err
	}
	return s.fs.Chmod(key, mode)
}

func (s *FSStore) write(key string, value []byte) error {
	if err := s.fs.MkdirAll(path.Dir(key), 0o755); err != nil {
		return err
	}
	return afero.WriteFile(s.fs, key, value, 0o644)
}

func (s *FSStore) Delete(_ context.Context, key string) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return sanitizeFSError(s.fs.Remove(key), key)
}

func (s *FSStore) List(_ context.Context, prefix string) ([]Entry, error) {
	prefix, err := cleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	root := "."
	if prefix != "" {
		root = prefix
	}
	info, err := s.fs.Stat(root)
	if err != nil {
		return nil, sanitizeFSError(err, root)
	}
	if !info.IsDir() {
		return []Entry{entryFromInfo(root, info)}, nil
	}
	entries := []Entry{}
	err = afero.Walk(s.fs, root, func(key string, info os.FileInfo, err error) error {
		if err != nil {
			logical := path.Clean(filepath.ToSlash(key))
			if logical == "" || logical == "." {
				logical = root
			}
			return sanitizeFSError(err, logical)
		}
		if key == "." || key == root {
			return nil
		}
		entries = append(entries, entryFromInfo(path.Clean(key), info))
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Compare(a.Key, b.Key)
	})
	return entries, nil
}

func (s *FSStore) Stat(_ context.Context, key string) (Entry, error) {
	key, err := CleanKey(key)
	if err != nil {
		return Entry{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	info, err := s.fs.Stat(key)
	if err != nil {
		return Entry{}, sanitizeFSError(err, key)
	}
	return entryFromInfo(key, info), nil
}

func sanitizeFSError(err error, logicalPath string) error {
	if err == nil {
		return nil
	}
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return &fs.PathError{
			Op:   pathErr.Op,
			Path: logicalPath,
			Err:  pathErr.Err,
		}
	}
	if linkErr, ok := errors.AsType[*os.LinkError](err); ok {
		return &os.LinkError{
			Op:  linkErr.Op,
			Old: logicalPath,
			New: logicalPath,
			Err: linkErr.Err,
		}
	}
	return err
}

func entryFromInfo(key string, info os.FileInfo) Entry {
	return Entry{
		Key:     key,
		Size:    info.Size(),
		IsDir:   info.IsDir(),
		ModTime: info.ModTime(),
	}
}
