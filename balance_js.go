//go:build js

package main

import (
	"fmt"
	"strings"
	"syscall/js"
)

// trialMode はURLに ?test=mode が付いているかを返す。
func trialMode(mode string) bool {
	search := js.Global().Get("location").Get("search")
	return js.Global().Get("URLSearchParams").New(search).Call("get", "test").Equal(js.ValueOf(mode))
}

func detectBalanceMode() bool { return trialMode("1") }

func detectScenarioMode() bool { return trialMode("2") }

func fetchSheet(source string) ([]byte, error) {
	if !strings.HasPrefix(source, "https://") {
		return nil, fmt.Errorf("Web版で読めるのはシートのURLだけです: %s", source)
	}
	// 直した数値がすぐ届くよう、ブラウザに残っている前の表は使わない。
	opts := map[string]any{"cache": "no-store"}
	if timeout := js.Global().Get("AbortSignal").Get("timeout"); timeout.Type() == js.TypeFunction {
		opts["signal"] = js.Global().Get("AbortSignal").Call("timeout", 20000)
	}
	return fetchBytes(source, opts)
}
