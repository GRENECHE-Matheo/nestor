package packserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandlerServesOnlyPacks(t *testing.T) {
	dir := t.TempDir()
	pack := "abcdef123456-0123456789ab.zip"
	require.NoError(t, os.WriteFile(filepath.Join(dir, pack), []byte("PK pack"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "abcdef123456.json"), []byte("{}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".upload-1"), []byte("partial"), 0o644))
	handler := Handler(dir)

	cases := []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/" + pack, http.StatusOK},
		{http.MethodHead, "/" + pack, http.StatusOK},
		{http.MethodPost, "/" + pack, http.StatusMethodNotAllowed},
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/abcdef123456.json", http.StatusNotFound},
		{http.MethodGet, "/.upload-1", http.StatusNotFound},
		{http.MethodGet, "/../" + pack, http.StatusNotFound},
		{http.MethodGet, "/abcdef123456-ffffffffffff.zip", http.StatusNotFound},
	}
	for _, c := range cases {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), c.method, c.path, nil))
		assert.Equal(t, c.status, recorder.Code, "%s %s", c.method, c.path)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+pack, nil))
	assert.Equal(t, "PK pack", recorder.Body.String())
	assert.Equal(t, "application/zip", recorder.Header().Get("Content-Type"))
}
