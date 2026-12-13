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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testYAMLDoc struct {
	Name  string `yaml:"name"`
	Count int    `yaml:"count"`
}

func TestMarshalLocalYAMLFile_AtomicAndPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	doc := testYAMLDoc{Name: "initial", Count: 1}
	if err := MarshalLocalYAMLFile(path, &doc); err != nil {
		t.Fatalf("MarshalLocalYAMLFile failed: %v", err)
	}

	var loaded testYAMLDoc
	if err := UnmarshalLocalFile(path, &loaded); err != nil {
		t.Fatalf("UnmarshalLocalFile failed: %v", err)
	}
	if loaded != doc {
		t.Fatalf("loaded = %+v, want %+v", loaded, doc)
	}

	if runtime.GOOS != "windows" {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatalf("os.Stat failed: %v", err)
		}
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Fatalf("file permissions = %v, want 0600", perm)
		}
	}

	// Ensure no leftover temp files remain in dir.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("os.ReadDir failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "config.yaml" {
		t.Fatalf("unexpected directory entries after atomic write: %v", entries)
	}
}

func TestMarshalLocalYAMLFile_ConcurrentReadWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := MarshalLocalYAMLFile(path, &testYAMLDoc{Name: "seed", Count: 0}); err != nil {
		t.Fatalf("seed MarshalLocalYAMLFile failed: %v", err)
	}

	const writers = 6
	const writesPerWriter = 15

	var wg sync.WaitGroup
	stopReaders := make(chan struct{})
	readerErrs := make(chan error, 1)

	// Concurrent reader verifying it never observes a partial/corrupted YAML file.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stopReaders:
				return
			default:
				var doc testYAMLDoc
				if err := UnmarshalLocalFile(path, &doc); err != nil {
					select {
					case readerErrs <- fmt.Errorf("concurrent read observed error: %w", err):
					default:
					}
					return
				}
				if doc.Name == "" {
					select {
					case readerErrs <- fmt.Errorf("concurrent read observed empty doc: %+v", doc):
					default:
					}
					return
				}
			}
		}
	}()

	var writerWG sync.WaitGroup
	writerErrs := make(chan error, writers*writesPerWriter)
	for w := range writers {
		writerWG.Add(1)
		go func(id int) {
			defer writerWG.Done()
			for i := range writesPerWriter {
				doc := testYAMLDoc{
					Name:  fmt.Sprintf("writer-%d", id),
					Count: i + 1,
				}
				if err := MarshalLocalYAMLFile(path, &doc); err != nil {
					writerErrs <- err
					return
				}
			}
		}(w)
	}

	writerWG.Wait()
	close(stopReaders)
	wg.Wait()
	close(writerErrs)

	select {
	case err := <-readerErrs:
		t.Fatal(err)
	default:
	}
	for err := range writerErrs {
		t.Fatalf("concurrent write failed: %v", err)
	}
}

func TestAcquireFileLock_SerializesGoroutines(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "config.lock")

	const workers = 8
	var active atomic.Int32
	var maxActive atomic.Int32
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lock, err := AcquireFileLock(lockPath)
			if err != nil {
				t.Errorf("AcquireFileLock failed: %v", err)
				return
			}
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			active.Add(-1)
			if err := lock.Unlock(); err != nil {
				t.Errorf("Unlock failed: %v", err)
			}
		}()
	}

	wg.Wait()
	if got := maxActive.Load(); got != 1 {
		t.Fatalf("expected mutual exclusion (maxActive=1), got %d", got)
	}
}

func TestAcquireFileLock_CrossProcess(t *testing.T) {
	if os.Getenv("MICROCKS_TEST_LOCK_HELPER") == "1" {
		lockPath := os.Getenv("MICROCKS_TEST_LOCK_PATH")
		counterPath := os.Getenv("MICROCKS_TEST_COUNTER_PATH")
		lock, err := AcquireFileLock(lockPath)
		if err != nil {
			os.Exit(2)
		}
		defer func() { _ = lock.Unlock() }()

		data, err := os.ReadFile(counterPath)
		if err != nil && !os.IsNotExist(err) {
			os.Exit(3)
		}
		var n int
		if len(data) > 0 {
			if _, err := fmt.Sscanf(string(data), "%d", &n); err != nil {
				os.Exit(4)
			}
		}
		time.Sleep(20 * time.Millisecond)
		if err := os.WriteFile(counterPath, []byte(fmt.Sprintf("%d", n+1)), 0o600); err != nil {
			os.Exit(5)
		}
		os.Exit(0)
	}

	dir := t.TempDir()
	lockPath := filepath.Join(dir, "config.lock")
	counterPath := filepath.Join(dir, "counter.txt")

	const procs = 4
	var wg sync.WaitGroup
	errs := make(chan error, procs)

	for range procs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=^TestAcquireFileLock_CrossProcess$")
			cmd.Env = append(os.Environ(),
				"MICROCKS_TEST_LOCK_HELPER=1",
				"MICROCKS_TEST_LOCK_PATH="+lockPath,
				"MICROCKS_TEST_COUNTER_PATH="+counterPath,
			)
			if out, err := cmd.CombinedOutput(); err != nil {
				errs <- fmt.Errorf("helper process failed: %v (%s)", err, string(out))
			}
		}()
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	data, err := os.ReadFile(counterPath)
	if err != nil {
		t.Fatalf("failed to read counter file: %v", err)
	}
	if got := string(data); got != fmt.Sprintf("%d", procs) {
		t.Fatalf("expected counter %d without lost updates, got %q", procs, got)
	}
}
