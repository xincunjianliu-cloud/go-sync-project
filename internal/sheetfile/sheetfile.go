// Package sheetfile reads the CSV of a spreadsheet tab for the tools and the
// PC version's balance test mode. It is apart from statsheet to keep net/http
// out of the web build.
package sheetfile

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Read reads a local path or an http(s) URL.
func Read(source string) ([]byte, error) {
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
