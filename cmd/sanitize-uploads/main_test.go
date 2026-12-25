package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDryRunThenReplaceOnlyUploads(t *testing.T) {
	dir := t.TempDir()
	var original bytes.Buffer
	require.NoError(t, png.Encode(&original, image.NewNRGBA(image.Rect(0, 0, 2, 2))))
	decorated := append(bytes.Clone(original.Bytes()), "private-location"...)
	paths := []string{filepath.Join("avatars", strings.Repeat("a", 32)+".png"),
		filepath.Join("listings", strings.Repeat("b", 32)+"-full.png"),
		filepath.Join("listings", strings.Repeat("b", 32)+"-thumb.png")}
	for _, p := range paths {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, p), decorated, 0600))
	}
	other := filepath.Join("avatars", "unrelated.png")
	require.NoError(t, os.WriteFile(filepath.Join(dir, other), decorated, 0600))
	check := func(p string, want []byte) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(dir, p))
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	require.Equal(t, report{scanned: 3, changed: 3, skipped: 1}, scan(dir, false))
	for _, p := range paths {
		check(p, decorated)
	}
	require.Equal(t, report{scanned: 3, changed: 3, skipped: 1}, scan(dir, true))
	for _, p := range paths {
		check(p, original.Bytes())
	}
	check(other, decorated)
	require.Equal(t, report{scanned: 3, skipped: 1}, scan(dir, true))
}

func TestInvalidImageAndSymlinkAreNotReplaced(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "avatars"), 0700))
	broken := filepath.Join(dir, "avatars", strings.Repeat("c", 32)+".jpg")
	require.NoError(t, os.WriteFile(broken, []byte("broken"), 0600))
	link := filepath.Join(dir, "avatars", strings.Repeat("d", 32)+".jpg")
	want := report{scanned: 1, failed: 1}
	if os.Symlink(broken, link) == nil {
		want.skipped++
	}
	require.Equal(t, want, scan(dir, true))
	data, err := os.ReadFile(broken)
	require.NoError(t, err)
	require.Equal(t, "broken", string(data))
}
