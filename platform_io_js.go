//go:build js

package main

import (
	"encoding/base64"
	"fmt"
	"syscall/js"
)

func readRuntimeFile(path string) ([]byte, error) {
	v, err := callLocalStorage("getItem", path)
	if err != nil {
		return nil, err
	}
	if v.IsNull() {
		return nil, fmt.Errorf("%s: not found", path)
	}
	data, err := base64.StdEncoding.DecodeString(v.String())
	if err != nil {
		return nil, fmt.Errorf("%s: decode failed: %w", path, err)
	}
	return data, nil
}

func writeRuntimeFile(path string, data []byte) error {
	encoded := base64.StdEncoding.EncodeToString(data)
	_, err := callLocalStorage("setItem", path, encoded)
	return err
}

func writeRuntimeFileAtomic(path string, data []byte) error {
	return writeRuntimeFile(path, data)
}

func callLocalStorage(method string, args ...any) (value js.Value, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			jsErr, ok := recovered.(js.Error)
			if !ok {
				panic(recovered)
			}
			err = fmt.Errorf("localStorage.%s: %v", method, jsErr)
		}
	}()
	// 保存を禁止しているブラウザでは、localStorageに触っただけで例外になる
	// (nullのこともある)。Getで起きた例外はrecoverでは受け止められず、ゲームごと
	// 止まるので、受け止められるCallで取り出す。
	storage := js.Global().Get("Reflect").Call("get", js.Global(), "localStorage")
	if !storage.Truthy() {
		return js.Null(), fmt.Errorf("localStorage.%s: 使えません", method)
	}
	return storage.Call(method, args...), nil
}

// saveRuntimePNG はpixelsをPNGにしてpathへ保存する(サムネイル用)。
// 変換はブラウザに任せて裏で行い、失敗したら保存しない。
func saveRuntimePNG(path string, pixels []byte, width, height int) {
	pixels = append([]byte(nil), pixels...)
	go func() {
		global := js.Global()
		canvas := global.Get("document").Call("createElement", "canvas")
		canvas.Set("width", width)
		canvas.Set("height", height)
		ctx := canvas.Call("getContext", "2d")
		if !ctx.Truthy() {
			return
		}

		imageData := ctx.Call("createImageData", width, height)
		js.CopyBytesToJS(imageData.Get("data"), pixels)
		ctx.Call("putImageData", imageData, 0, 0)

		blobReady := make(chan js.Value, 1)
		callback := js.FuncOf(func(this js.Value, args []js.Value) any {
			blobReady <- args[0]
			return nil
		})
		canvas.Call("toBlob", callback, "image/png")
		blob := <-blobReady
		callback.Release()
		canvas.Set("width", 0)
		canvas.Set("height", 0)
		if !blob.Truthy() {
			return
		}
		buffer, err := awaitPromise(blob.Call("arrayBuffer"))
		if err != nil {
			return
		}
		u8 := global.Get("Uint8Array").New(buffer)
		encoded := make([]byte, u8.Get("length").Int())
		js.CopyBytesToGo(encoded, u8)
		writeRuntimeFile(path, encoded)
	}()
}

func runtimeFileExists(path string) bool {
	v, err := callLocalStorage("getItem", path)
	return err == nil && !v.IsNull()
}
