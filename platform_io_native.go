//go:build !js

package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

// runtimeFileDir は、セーブデータや設定を置くフォルダ。空なら今のフォルダ
// (exeと同じ場所)。テストは一時フォルダに変えて、本物の記録に触らない。
var runtimeFileDir string

func runtimeFilePath(path string) string {
	if runtimeFileDir == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(runtimeFileDir, path)
}

func readRuntimeFile(path string) ([]byte, error) {
	return os.ReadFile(runtimeFilePath(path))
}

func writeRuntimeFile(path string, data []byte) error {
	return os.WriteFile(runtimeFilePath(path), data, 0644)
}

func writeRuntimeFileAtomic(path string, data []byte) error {
	path = runtimeFilePath(path)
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

// saveRuntimePNG はpixelsをPNGにしてpathへ保存する(サムネイル用)。
// 失敗したら保存しない。
func saveRuntimePNG(path string, pixels []byte, width, height int) {
	img := &image.NRGBA{
		Pix:    pixels,
		Stride: 4 * width,
		Rect:   image.Rect(0, 0, width, height),
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return
	}
	writeRuntimeFile(path, buf.Bytes())
}

func runtimeFileExists(path string) bool {
	_, err := os.Stat(runtimeFilePath(path))
	return err == nil
}
