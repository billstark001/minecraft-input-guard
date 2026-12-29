package diagnostic

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLogBoundedAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "guard.log")
	for i := byte(1); i <= 3; i++ {
		f, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(bytes.Repeat([]byte{i}, fileLimit)); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatalf("unexpected logs: %v, %v", files, err)
	}
	for file, want := range map[string]byte{path: 3, path + ".1": 2} {
		b, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(b, bytes.Repeat([]byte{want}, fileLimit)) {
			t.Errorf("rotation failed for %s: size %d err %v", file, len(b), err)
		}
	}
}

func TestLogKeepsRecordsWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guard.log")
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(make([]byte, fileLimit+1)); err == nil {
		t.Fatal("oversized record accepted")
	}
	if _, err := f.Write(make([]byte, fileLimit-1)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("new\n")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new\n" {
		t.Fatalf("split record: %v %d", err, len(data))
	}
}

func TestOversizedPreviousLogKeepsRecentTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "previous.log")
	recent := bytes.Repeat([]byte("b"), fileLimit)
	if err := os.WriteFile(path, append([]byte("old"), recent...), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write([]byte("startup\n")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path + ".1")
	if err != nil || !bytes.Equal(data, recent) {
		t.Fatalf("wrong backup: %d bytes %v", len(data), err)
	}
}
