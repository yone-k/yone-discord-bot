package httptransport

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/oasdiff/yaml"
)

func TestOpenAPI(t *testing.T) {
	routes, err := NewBusinessRoutes(nil, nil, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(Config{Token: "test-token", Check: func(context.Context) error { return nil }, Routes: routes})
	if err != nil {
		t.Fatal(err)
	}
	get := func(auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for name, auth := range map[string]string{"missing": "", "wrong": "Bearer wrong"} {
		t.Run(name, func(t *testing.T) {
			w := get(auth)
			checkProblem(t, w, http.StatusUnauthorized, nil)
			if w.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Error("missing Bearer challenge")
			}
		})
	}
	t.Run("matches generated contract", func(t *testing.T) {
		w := get("Bearer test-token")
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("status=%d content-type=%q", w.Code, w.Header().Get("Content-Type"))
		}
		data, err := os.ReadFile("../../../../api/generated/openapi.yaml")
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		if err := yaml.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Error("OpenAPI response differs from generated YAML")
		}
	})
}
