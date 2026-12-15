package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/dole-osh-compliance-pack-ra-11058/internal/osh"
)

func TestOpenStoreOnAMissingFileLeavesNothingBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("looking at the tool must not create a file")
	}
	store.Read(func(reg *osh.Register) {
		if len(reg.Params.Items) == 0 {
			t.Error("a fresh register still carries the figure list")
		}
	})
}

func TestSaveIsOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(reg *osh.Register) error {
		_, err := reg.PutWorker(osh.Worker{Code: "W1", Name: "Juan dela Cruz", HiredOn: osh.MustParseDate("2024-01-01")})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("mode = %04o; the file holds medical dates and accident records and is the owner's alone", mode)
	}
	// No temporary files left beside it.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("a temporary file was left behind: %s", entry.Name())
		}
	}
}

func TestAFailedWriteLeavesTheRegisterUntouched(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(reg *osh.Register) error {
		_, err := reg.PutWorker(osh.Worker{Code: "W1", HiredOn: osh.MustParseDate("2024-01-01")})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// A rejected edit: a worker with no start date.
	if err := store.Write(func(reg *osh.Register) error {
		_, err := reg.PutWorker(osh.Worker{Code: "W2"})
		return err
	}); err == nil {
		t.Fatal("a worker with no start date must be refused")
	}
	store.Read(func(reg *osh.Register) {
		if len(reg.Workers) != 1 {
			t.Errorf("a rejected edit must not reach the register, got %d workers", len(reg.Workers))
		}
	})
}

func TestABrokenDataFileStopsTheToolRatherThanStartingEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("{ this is not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenStore(path)
	if err == nil {
		t.Fatal("an empty screen where somebody's accident register should be is the worst way to report a broken file")
	}
	if !strings.Contains(err.Error(), "will not start with an empty register") {
		t.Errorf("the error must say why it refused, got %v", err)
	}
}

func TestAnEmptyFileIsAFreshRegister(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Fatalf("a zero-length file is a register nobody has written to yet: %v", err)
	}
}

func TestReloadingSeesWhatWasSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(reg *osh.Register) error {
		if _, err := reg.PutWorker(osh.Worker{Code: "W1", HiredOn: osh.MustParseDate("2024-01-01")}); err != nil {
			return err
		}
		_, err := reg.Ledger.Append(osh.Entry{Kind: osh.KindAccident, Accident: &osh.Accident{
			Ref: "A1", OccurredOn: osh.MustParseDate("2026-02-01"), Category: "injury", WorkerCode: "W1",
		}}, testClock, osh.MustParseDate("2026-03-01"))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(reg *osh.Register) {
		if len(reg.Workers) != 1 {
			t.Errorf("workers = %d", len(reg.Workers))
		}
		if len(reg.Ledger.Entries) != 1 {
			t.Errorf("ledger entries = %d", len(reg.Ledger.Entries))
		}
		if len(reg.Program.Sections) == 0 {
			t.Error("the programme template must come back")
		}
	})
}
