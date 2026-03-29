package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindInCurrentDir(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "zpe.toml")
	if err := os.WriteFile(configPath, []byte("[services.a]\nsource = \"file\"\nlog_path = \"./a.log\"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := Find(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != configPath {
		t.Errorf("Find() = %q, want %q", got, configPath)
	}
}

func TestFindInParentDir(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "zpe.toml")
	if err := os.WriteFile(configPath, []byte("[services.a]\nsource = \"file\"\nlog_path = \"./a.log\"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	nested := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}

	got, err := Find(nested)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != configPath {
		t.Errorf("Find() = %q, want %q", got, configPath)
	}
}

func TestFindNotFound(t *testing.T) {
	dir := t.TempDir()
	_, err := Find(dir)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
