package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdminModelsEndpoint(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/admin/models", nil)
	w := httptest.NewRecorder()
	s.adminModels(w, req)
	if w.Code != 200 {
		t.Fatalf("status=%d", w.Code)
	}
	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode admin models response: %v", err)
	}
	if len(body.Data) != 1 {
		t.Fatalf("expected 1 model in catalog, got %d: %s", len(body.Data), w.Body.String())
	}
	if body.Data[0]["id"] != "gpt-5.6-reasoning" || body.Data[0]["display_name"] != "GPT-5.6 Reasoning" {
		t.Fatalf("unexpected model entry: %#v", body.Data[0])
	}
}
