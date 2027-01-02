package gopaycli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRegularInputRejectsReplacement(t *testing.T) {
	dir := privateDir(t)
	original := filepath.Join(dir, "original")
	other := filepath.Join(dir, "other")
	for _, name := range []string{original, other} {
		if err := os.WriteFile(name, []byte("input"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, open := range []func(string) (*os.File, error){
		func(string) (*os.File, error) { return nil, os.ErrPermission },
		func(string) (*os.File, error) { return os.Open(other) },
		func(name string) (*os.File, error) {
			f, err := os.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
			return f, nil
		},
	} {
		if b, err := readRegular(original, 10, os.Lstat, open); err == nil || b != nil {
			t.Fatal("changed file accepted")
		}
	}
	c := &call{args: map[string]string{}}
	t.Setenv("GOPAY_INPUT_MERCHANT_PRIVATE_KEY", "private-fixture")
	t.Setenv("GOPAY_INPUT_PLATFORM_PUBLIC_KEY", "")
	if priv, pub, err := c.keys("INPUT"); err == nil || priv != "" || pub != "" {
		t.Fatal("partial credentials returned")
	}
}

func TestPrivateStateDirectorySelection(t *testing.T) {
	dir := privateDir(t)
	c := reservationCall(0)
	t.Setenv("GOPAY_STATE_DIR", dir)
	if err := reserve("", c); err != nil {
		t.Fatal(err)
	}
	if err := reserve(dir, c); !errors.Is(err, os.ErrExist) {
		t.Fatal("state directory override ignored")
	}
	if err := recordReceipt("relative", c, map[string]string{"fixture": "yes"}); err == nil {
		t.Fatal("invalid directory accepted")
	}
	if err := recordReceipt(dir, c, nil); err == nil {
		t.Fatal("empty receipt saved")
	}
	t.Setenv("GOPAY_STATE_DIR", "")
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	root, err := openStateRoot("")
	if err != nil {
		t.Fatal(err)
	}
	root.Close()
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "gopay", "operations")); err != nil {
		t.Fatal("fallback state directory missing")
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("AppData", "")
	if _, err := os.UserConfigDir(); err != nil {
		if root, err := openStateRoot(""); err == nil || root != nil {
			t.Fatal("missing user directory ignored")
		}
	}
}

func TestPrivateStateDirectoryPermissionPolicy(t *testing.T) {
	dir := privateDir(t)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !privateStateDirectory(info, true) || runtime.GOOS != "windows" && !privateStateDirectory(info, false) {
		t.Fatal("private directory rejected")
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	fileInfo, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if privateStateDirectory(fileInfo, true) || privateStateDirectory(fileInfo, false) || privateStateDirectory(nil, false) {
		t.Fatal("non-directory accepted")
	}
	if root, err := openStateRootWith(filepath.Join(dir, "lstat-failure"), func(string) (os.FileInfo, error) {
		return nil, os.ErrPermission
	}); err == nil || root != nil {
		t.Fatal("Lstat failure accepted")
	}
	root, err := openStateRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := syncStateRootWith(root, true, func(*os.File) error { return nil }); err != nil {
		t.Fatal(err)
	}
	syncFile := filepath.Join(dir, "sync")
	if err := os.WriteFile(syncFile, []byte("sync"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := syncStateRootWith(syncOnlyRoot{path: syncFile}, false, func(*os.File) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := syncStateRootWith(failingReservationRoot{failure: "dir"}, false, func(*os.File) error { return nil }); err == nil {
		t.Fatal("sync open failure accepted")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		info, err = os.Stat(dir)
		if err != nil || privateStateDirectory(info, false) || !privateStateDirectory(info, true) {
			t.Fatal("world-readable directory accepted")
		}
	}
}

type syncOnlyRoot struct{ path string }

func (r syncOnlyRoot) OpenFile(string, int, os.FileMode) (*os.File, error) {
	return nil, os.ErrPermission
}
func (r syncOnlyRoot) Lstat(string) (os.FileInfo, error) { return nil, os.ErrPermission }
func (r syncOnlyRoot) Remove(string) error               { return os.ErrPermission }
func (r syncOnlyRoot) Open(string) (*os.File, error)     { return os.Open(r.path) }

type failingReservationRoot struct {
	*os.Root
	failure string
}

func (r failingReservationRoot) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	f, err := r.Root.OpenFile(name, flag, perm)
	if err == nil && r.failure == "write" {
		f.Close()
	}
	return f, err
}
func (r failingReservationRoot) Remove(name string) error {
	if r.failure == "rollback" {
		return os.ErrPermission
	}
	return r.Root.Remove(name)
}
func (r failingReservationRoot) Open(name string) (*os.File, error) {
	if r.failure == "dir" {
		return nil, os.ErrPermission
	}
	return r.Root.Open(name)
}

func TestReservationStorageFailuresKeepIntent(t *testing.T) {
	for _, failure := range []string{"write", "rollback", "dir"} {
		if failure == "dir" && runtime.GOOS == "windows" {
			continue
		}
		t.Run(failure, func(t *testing.T) {
			root, err := openStateRoot(privateDir(t))
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			names := []string{"first"}
			if failure == "rollback" {
				if err := writeDigest(root, "existing", "old"); err != nil {
					t.Fatal(err)
				}
				names = append(names, "existing")
			}
			err = reserveFiles(failingReservationRoot{root, failure}, names, "new\n")
			if err == nil || errors.Is(err, os.ErrExist) {
				t.Fatal("storage failure incorrectly classified", err)
			}
			if _, err := root.Stat("first"); err != nil {
				t.Error("partial reservation removed", err)
			}
			if failure == "rollback" && !recordedDigest(root, "existing", "old") {
				t.Fatal("other caller's intent changed")
			}
		})
	}
}

type cancelAfterPreflight struct {
	context.Context
	stop context.CancelFunc
}

func (c cancelAfterPreflight) Err() error { err := c.Context.Err(); c.stop(); return err }

func TestTransportRechecksCancellationBeforeSending(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(cancelAfterPreflight{ctx, cancel}, "GET", "https://fixture.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := reservationCall(0)
	tx := newTransport(runner{stateDir: privateDir(t)}, c)
	if tx.base != http.DefaultTransport {
		t.Fatal("default transport changed")
	}
	if err = tx.admit(req); !errors.Is(err, context.Canceled) || tx.sent {
		t.Fatal("request marked sent after cancellation", err)
	}
	if err := reserve(tx.dir, c); !errors.Is(err, os.ErrExist) {
		t.Fatal("intent lost after cancellation")
	}
	if _, err := (runner{}).read("-", 10); err == nil || errors.Is(err, io.EOF) {
		t.Fatal("missing input")
	}
}
