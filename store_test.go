package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A damaged file that opens as empty is one of the worst failures for an
// append-only record: it would silently discard the real log. OpenStore must
// refuse an empty or corrupt file rather than start fresh over it.
func TestOpenStoreRefusesAnEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("an empty data file must be refused, not opened as a new log")
	}
}

func TestOpenStoreRefusesCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file must be refused")
	}
}

func TestOpenStoreMissingFileStartsEmpty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "does-not-exist.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatalf("a missing file should start an empty log, got %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening must not create the file until something is saved")
	}
	_ = s
}
