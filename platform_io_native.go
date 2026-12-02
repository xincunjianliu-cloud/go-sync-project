//go:build !js

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

func readRuntimeFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func writeRuntimeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0644)
}

func writeRuntimeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	return nil
}

func saveRuntimePNG(path string, pixels []byte, width, height int, done func(error)) {
	img := &image.NRGBA{
		Pix:    pixels,
		Stride: 4 * width,
		Rect:   image.Rect(0, 0, width, height),
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		done(fmt.Errorf("PNG encode: %w", err))
		return
	}
	done(writeRuntimeFile(path, buf.Bytes()))
}

func runtimeFileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
