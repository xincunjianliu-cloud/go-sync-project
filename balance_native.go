//go:build !js

package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// PC版は go run . -balance でお試しモードになる(Web版は ?test=1)。
var devBalance = flag.Bool("balance", false, "お試しモード(スプレッドシートの数値ですぐ戦う)で始める")

func detectBalanceMode() bool { return *devBalance }

func fetchStatSheet(source string) ([]byte, error) {
	if !strings.HasPrefix(source, "http://") && !strings.HasPrefix(source, "https://") {
		return os.ReadFile(source)
	}
	client := http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(source)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}
