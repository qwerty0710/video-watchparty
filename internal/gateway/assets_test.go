package gateway

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/adithya/watchparty/internal/config"
)

func TestBuiltAssetsUseURLPathsOnWindows(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "assets", "main.js"), []byte("console.log('served')"), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{WebDir: root}, nil, nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/assets/main.js", nil))
	if w.Code != 200 || w.Body.String() != "console.log('served')" {
		t.Fatalf("asset response %d %s", w.Code, w.Body)
	}
}
