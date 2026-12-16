package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestSaveImageWritesOriginalPNG(t *testing.T) {
	png := testImage(t, 8, 4, 123)
	e, err := newEntry("", png, "test")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "截图.png")
	if err := os.WriteFile(path, []byte("previous file"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved, err := saveImage(e, nil, func(opts mygo.SaveDialogOptions) (string, error) {
		if filepath.Ext(opts.DefaultPath) != ".png" {
			t.Fatalf("default name is not a PNG: %q", opts.DefaultPath)
		}
		return path, nil
	})
	if err != nil || !saved {
		t.Fatalf("save returned %v, %v", saved, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, png) {
		t.Fatalf("saved file differs from clipboard PNG: %v", err)
	}
}

func TestSaveImageCancellationAndFailure(t *testing.T) {
	e, err := newEntry("", testImage(t, 4, 4, 123), "test")
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := saveImage(e, nil, func(mygo.SaveDialogOptions) (string, error) { return "", nil }); saved || err != nil {
		t.Fatalf("cancel returned %v, %v", saved, err)
	}
	saved, err := saveImage(entry(t, "text"), nil, func(mygo.SaveDialogOptions) (string, error) {
		t.Fatal("a text entry opened the image dialog")
		return "", nil
	})
	if saved || err == nil {
		t.Fatalf("text entry returned %v, %v", saved, err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "directory.png")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	saved, err = saveImage(e, nil, func(mygo.SaveDialogOptions) (string, error) { return path, nil })
	var pathError *os.LinkError
	if saved || !errors.As(err, &pathError) {
		t.Fatalf("write failure returned %v, %v", saved, err)
	}
	paths, err := os.ReadDir(dir)
	if err != nil || len(paths) != 1 || paths[0].Name() != "directory.png" || !paths[0].IsDir() {
		t.Fatalf("failed save left extra files or replaced the destination: %v, %v", paths, err)
	}
}
