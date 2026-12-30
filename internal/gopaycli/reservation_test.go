package gopaycli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func reservationCall(index int) *call {
	c := &call{command: command{kind: submit}, args: map[string]string{"live": "true"}, host: "fixture.invalid", plan: plan{
		Provider: "huiju", Environment: "test", merchant: "M", scope: "remit", Reference: "SHARED",
	}}
	if index != 0 {
		c.Reference = "BATCH" + strconv.Itoa(index)
		c.scope = "batch-remit"
		c.related = []reference{{"remit", "SHARED"}, {"remit", "UNIQUE" + strconv.Itoa(index)}}
	}
	return c
}

func TestReservationConflictRollback(t *testing.T) {
	dir := privateDir(t)
	single := reservationCall(0)
	if err := reserve(dir, single); err != nil {
		t.Fatal(err)
	}
	name := single.reservationName(reference{"remit", "SHARED"})
	path := filepath.Join(dir, name)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rolledBack := false
	for i := 1; i <= 12; i++ {
		c := reservationCall(i)
		names, err := c.reservationNames()
		if err != nil {
			t.Fatal(err)
		}
		if names[0] != name {
			rolledBack = true
		}
		if err := reserve(dir, c); !errors.Is(err, os.ErrExist) {
			t.Fatal("wrong duplicate response", err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
			t.Error("conflict left unrelated reservations")
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) || !rolledBack {
		t.Error("pre-existing reservation changed or rollback was not exercised")
	}
	b := reservationCall(1)
	b.related[1] = b.related[0]
	if err := reserve(dir, b); err == nil || errors.Is(err, os.ErrExist) {
		t.Fatal("duplicate order in same batch")
	}
	b.related[0].id = ""
	if err := reserve(dir, b); err == nil {
		t.Fatal("empty reservation accepted")
	}
	if reserve(dir, &call{}) == nil {
		t.Fatal("empty identity accepted")
	}
}

func TestSubmitAcrossProcesses(t *testing.T) {
	if os.Getenv("GOPAY_TEST_RESERVE_CHILD") == "1" {
		if len(os.Args) < 4 || os.Args[len(os.Args)-3] != "--" {
			t.Fatal("missing child parameters")
		}
		dir := os.Args[len(os.Args)-2]
		index, err := strconv.Atoi(os.Args[len(os.Args)-1])
		if err != nil || index < 0 || index >= 6 {
			t.Fatal("invalid test index")
		}
		c := reservationCall(index)
		tx := newTransport(runner{stateDir: dir, transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			fmt.Println("submitted-once")
			return nil, errors.New("simulated unknown")
		})}, c)
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://fixture.invalid/pay", nil)
		if _, err := tx.RoundTrip(req); err == nil {
			t.Fatal("expected mock or local conflict")
		}
		if !tx.sent && tx.blocked != "request already reserved, query the original reference" {
			t.Fatal("failed without a conflicting order")
		}
		return
	}
	dir := privateDir(t)
	const workers = 6
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var output [workers]bytes.Buffer
	var group sync.WaitGroup
	start := make(chan struct{})
	for i := range workers {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSubmitAcrossProcesses$", "--", dir, strconv.Itoa(i))
		cmd.Env = []string{"GOPAY_TEST_RESERVE_CHILD=1", "GOCOVERDIR=" + t.TempDir()}
		for _, key := range []string{"SystemRoot", "TEMP", "TMP", "TMPDIR", "HOME"} {
			if v := os.Getenv(key); v != "" {
				cmd.Env = append(cmd.Env, key+"="+v)
			}
		}
		cmd.Stdout = &output[i]
		cmd.Stderr = io.Discard
		group.Go(func() {
			<-start
			if err := cmd.Run(); err != nil {
				t.Errorf("child %d did not finish: %v", i, err)
			}
		})
	}
	close(start)
	group.Wait()
	sent, expected := 0, 1
	for i := range workers {
		n := strings.Count(output[i].String(), "submitted-once")
		sent += n
		if n > 0 && i != 0 {
			expected = 3
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || sent != 1 || len(files) != expected {
		t.Fatalf("sent=%d persistent records=%d want=%d", sent, len(files), expected)
	}
	// 模拟已发送但结果未知，另一个进程结束后仍不得重新提交。
	if !errors.Is(reserve(dir, reservationCall(0)), os.ErrExist) {
		t.Fatal("unknown result released")
	}
	for _, file := range files {
		b, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil || len(b) != 65 || len(file.Name()) != 71 || strings.Contains(string(b), "SHARED") {
			t.Fatal("raw order written to state")
		}
	}
}

func TestConcurrentRoundTrips(t *testing.T) {
	var group sync.WaitGroup
	var calls atomic.Int32
	c := reservationCall(1)
	tx := newTransport(runner{stateDir: privateDir(t), transport: roundTrip(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New("simulated timeout")
	})}, c)
	for range 12 {
		group.Go(func() {
			r, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://fixture.invalid/payment", nil)
			_, _ = tx.RoundTrip(r)
		})
	}
	group.Wait()
	if calls.Load() != 1 {
		t.Fatal("more than one dispatch")
	}
}
