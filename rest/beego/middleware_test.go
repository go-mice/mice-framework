package restbeego

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStatusResponseWriterUnwrapsForResponseController(t *testing.T) {
	rec := httptest.NewRecorder()
	writer := &statusResponseWriter{ResponseWriter: rec}
	if err := http.NewResponseController(writer).Flush(); err != nil {
		t.Fatal(err)
	}
	if !rec.Flushed {
		t.Fatal("flush did not reach underlying writer")
	}
}
