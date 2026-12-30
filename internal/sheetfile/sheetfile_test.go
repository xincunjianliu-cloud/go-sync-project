package sheetfile

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A published sheet answers with a redirect to the file. An error page must
// not be taken for a sheet.
func TestRead(t *testing.T) {
	const csv = "名前,HP\nスライム1,120\n"
	mux := http.NewServeMux()
	mux.Handle("/export", http.RedirectHandler("/file", http.StatusTemporaryRedirect))
	mux.HandleFunc("/file", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(csv)) })
	server := httptest.NewServer(mux)
	defer server.Close()

	path := filepath.Join(t.TempDir(), "sheet.csv")
	if err := os.WriteFile(path, []byte(csv), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{server.URL + "/export", path} {
		if data, err := Read(source); err != nil || string(data) != csv {
			t.Errorf("Read(%q) = %q, %v", source, data, err)
		}
	}
	for _, source := range []string{server.URL + "/missing", path + ".missing"} {
		if data, err := Read(source); err == nil {
			t.Errorf("Read(%q) = %q, want an error", source, data)
		}
	}
}
