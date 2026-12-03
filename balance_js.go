//go:build js

package main

import (
	"fmt"
	"strings"
	"syscall/js"
)

// detectBalanceMode はURLに ?test=1 が付いているかを返す。
func detectBalanceMode() bool {
	search := js.Global().Get("location").Get("search")
	return js.Global().Get("URLSearchParams").New(search).Call("get", "test").Equal(js.ValueOf("1"))
}

func fetchStatSheet(source string) ([]byte, error) {
	if !strings.HasPrefix(source, "https://") {
		return nil, fmt.Errorf("Web版で読めるのは公開したシートのURLだけです: %s", source)
	}
	// 直した数値がすぐ届くよう、ブラウザに残っている前の表は使わない。
	opts := map[string]any{"cache": "no-store"}
	if timeout := js.Global().Get("AbortSignal").Get("timeout"); timeout.Type() == js.TypeFunction {
		opts["signal"] = js.Global().Get("AbortSignal").Call("timeout", 20000)
	}
	return fetchBytes(source, opts)
}
