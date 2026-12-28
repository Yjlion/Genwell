package kobold

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yjlion/genwell/internal/backend"
)

// koboldcpp can restart between two questions of one probe. What is left
// unanswered must not look like another model.
func TestProbeDuringRestart(t *testing.T) {
	for _, gone := range []string{"/v1/models", "/sdapi/v1/sd-models"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case gone:
				panic(http.ErrAbortHandler) // hangs up
			case "/api/extra/version":
				_, _ = io.WriteString(w, `{"result":"KoboldCpp","version":"1.127","llm":true,"txt2img":true}`)
			case "/v1/models":
				_, _ = io.WriteString(w, `{"data":[{"id":"koboldcpp/writer"}]}`)
			default:
				http.NotFound(w, r)
			}
		}))
		caps, err := New(s.URL, "").Probe(context.Background())
		s.Close()
		if !errors.Is(err, backend.ErrOffline) {
			t.Errorf("%s: %+v %v", gone, caps, err)
		}
	}
}
