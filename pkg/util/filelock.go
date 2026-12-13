/*
 * Copyright The Microcks Authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *  http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package util

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	inProcessLocksMu sync.Mutex
	inProcessLocks   = make(map[string]*sync.Mutex)
)

func getProcessMutex(key string) *sync.Mutex {
	inProcessLocksMu.Lock()
	defer inProcessLocksMu.Unlock()

	mu, ok := inProcessLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		inProcessLocks[key] = mu
	}
	return mu
}

// FileLock represents an exclusive lock backed by both an in-process mutex
// and an OS-level advisory file lock.
type FileLock struct {
	mu   *sync.Mutex
	file *os.File
}

// AcquireFileLock acquires an exclusive lock on the specified lock file path.
// Callers must call Unlock() when finished.
func AcquireFileLock(path string) (*FileLock, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = filepath.Clean(path)
	}

	mu := getProcessMutex(absPath)
	mu.Lock()

	if err := os.MkdirAll(filepath.Dir(absPath), 0o750); err != nil {
		mu.Unlock()
		return nil, err
	}

	// #nosec G304 -- lock file path is derived from the local config path.
	f, err := os.OpenFile(absPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		mu.Unlock()
		return nil, err
	}

	if err := lockFile(f); err != nil {
		_ = f.Close()
		mu.Unlock()
		return nil, err
	}

	return &FileLock{mu: mu, file: f}, nil
}

// Unlock releases the OS-level file lock and the in-process mutex.
func (l *FileLock) Unlock() error {
	if l == nil {
		return nil
	}
	defer l.mu.Unlock()

	unlockErr := unlockFile(l.file)
	closeErr := l.file.Close()
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}
