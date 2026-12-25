package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

var uploadName = regexp.MustCompile(`^[a-f0-9]{32}(-full|-thumb)?\.(jpg|png)$`)

type report struct {
	scanned, changed, skipped, failed int
}

func main() {
	dir := flag.String("dir", "", "GoGET UPLOAD_DIR containing avatars/ or listings/")
	apply := flag.Bool("apply", false, "replace files after taking a private backup")
	flag.Parse()
	if *dir == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	result := scan(*dir, *apply)
	fmt.Printf("apply=%t scanned=%d changed=%d skipped=%d failed=%d\n", *apply, result.scanned, result.changed, result.skipped, result.failed)
	if result.failed > 0 {
		os.Exit(1)
	}
}

func scan(dir string, apply bool) report {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return report{failed: 1}
	}
	defer func() { _ = root.Close() }()
	var result report
	found := false
	for _, folder := range []string{"avatars", "listings"} {
		info, err := root.Lstat(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			result.failed++
			continue
		}
		entries, err := fs.ReadDir(root.FS(), folder)
		if err != nil {
			result.failed++
			continue
		}
		found = true
		for _, entry := range entries {
			if !uploadName.MatchString(entry.Name()) || !entry.Type().IsRegular() {
				result.skipped++
				continue
			}
			result.scanned++
			path := filepath.Join(folder, entry.Name())
			changed, err := sanitize(root, path, apply)
			if err != nil {
				result.failed++
			} else if changed {
				result.changed++
			}
		}
	}
	if !found && result.failed == 0 {
		result.failed++
	}
	return result
}

func sanitize(root *os.Root, path string, apply bool) (bool, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return false, errors.New("invalid upload")
	}
	data, err := root.ReadFile(path)
	if err != nil {
		return false, err
	}
	clean, ext, err := usecase.SanitizeUpload(data)
	if err != nil {
		return false, err
	}
	if ext != filepath.Ext(path) {
		return false, errors.New("unexpected image format")
	}
	if bytes.Equal(clean, data) {
		return false, nil
	}
	if !apply {
		return true, nil
	}

	tempName := filepath.Join(filepath.Dir(path), ".clean-"+rand.Text())
	temp, err := root.OpenFile(tempName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return false, err
	}
	defer func() { _ = root.Remove(tempName) }()
	_, err = temp.Write(clean)
	if err == nil {
		err = temp.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return false, err
	}
	return true, root.Rename(tempName, path)
}
