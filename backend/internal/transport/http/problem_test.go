package httptransport

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oapi-codegen/nullable"
	"github.com/yone-k/yone-discord-bot/backend/internal/application"
	"github.com/yone-k/yone-discord-bot/backend/internal/domain"
	api "github.com/yone-k/yone-discord-bot/backend/internal/transport/http/generated"
)

func checkProblem(t *testing.T, w *httptest.ResponseRecorder, status int, want map[string]string) {
	t.Helper()
	var p struct {
		Type, Title, Detail, Code string
		Status                    int
		Errors                    []struct{ In, Name, Pointer, Detail string }
	}
	if json.Unmarshal(w.Body.Bytes(), &p) != nil || w.Code != status || p.Status != status || p.Title != http.StatusText(status) || p.Type != "about:blank" || p.Detail == "" || w.Header().Get("Content-Type") != "application/problem+json" || strings.Contains(w.Body.String(), "SECRET") || len(p.Errors) != len(want) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	for _, e := range p.Errors {
		key := e.In + ":" + e.Name + e.Pointer
		if want[key] == "" || !strings.Contains(e.Detail, want[key]) {
			t.Errorf("unexpected violation %s", w.Body.String())
		}
		delete(want, key)
	}
}
func TestProblemResponses(t *testing.T) {
	mux := pathIDMux{http.NewServeMux()}
	mux.HandleFunc("GET /v1/lists/{channelId}", func(http.ResponseWriter, *http.Request) { t.Fatal("invalid path accepted") })
	h, err := ValidateRoutes(mux)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body, kind string
		status                   int
		want                     map[string]string
	}{
		{"POST", "/v1/inventories/123/items", "{SECRET", "AddInventoryCommand", 400, map[string]string{"body:": "JSON"}},
		{"POST", "/v1/inventories/123/items", `{"name":"x","category":null,"stock":"2"}`, "SECRET", 422, map[string]string{"header:X-Operation-Kind": "allowed"}},
		{"POST", "/v1/inventories/123/items", `{"stock":42,"category":"SECRET"}`, "AddInventoryCommand", 400, map[string]string{"body:/name": "required", "body:/stock": "string"}},
		{"POST", "/v1/inventories/123/bulk", `{"items":[{"name":"a","category":null,"id":"","stock":"SECRET"}]}`, "AddInventoryCommand", 422, map[string]string{"body:/items/0/id": "at least 1", "body:/items/0/stock": "decimal"}},
		{"POST", "/v1/reminders/123/tasks", `{"title":"SECRET","description":null,"timeOfDay":"25:00","intervalDays":0,"remindBeforeMinutes":10081,"inventoryItems":[]}`, "AddInventoryCommand", 422, map[string]string{"body:/intervalDays": "at least 1", "body:/remindBeforeMinutes": "at most 10080", "body:/timeOfDay": "HH:mm"}},
		{"POST", "/v1/reminders/123/tasks", `{"title":"SECRET","description":null,"timeOfDay":"12:00","intervalDays":2147483648,"remindBeforeMinutes":10,"inventoryItems":[]}`, "AddInventoryCommand", 422, map[string]string{"body:/intervalDays": "int32"}},
		{"POST", "/v1/inventories/123/items", `{"name":"SECRET","category":null,"stock":"2"}`, "InitListCommand", 400, map[string]string{"header:X-Operation-Kind": "operation"}},
		{"GET", "/v1/lists/~SECRET!", "", "", 400, map[string]string{"path:channelId": "base64url"}},
		{"GET", "/v1/nursery-menus?from=SECRET", "", "", 400, map[string]string{"query:from": "YYYY-MM-DD", "query:to": "required"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.kind != "" {
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("X-Actor-Id", "999")
				r.Header.Set("X-Operation-Kind", tc.kind)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			checkProblem(t, w, tc.status, tc.want)
		})
	}
}
func TestBusinessProblem(t *testing.T) {
	w := httptest.NewRecorder()
	writeFailure(w, domain.Fail("invalid_input", "channelId", "Path and body channel IDs must match"), slog.Default(), "")
	checkProblem(t, w, 422, map[string]string{"body:/channelId": "must match"})
}
func TestGeneratedBindingProblem(t *testing.T) {
	h, err := NewBusinessRoutes(nil, nil, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/v1/lists", nil)
	r.Header.Add("X-Core-Timeout-Ms", "10")
	r.Header.Add("X-Core-Timeout-Ms", "20")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	checkProblem(t, w, 400, map[string]string{"header:X-Core-Timeout-Ms": "once"})
}

func TestActorProblem(t *testing.T) {
	h := withOutputActorHeaders(http.NotFoundHandler())
	r := httptest.NewRequest("POST", "/v1/lists/1/items", nil)
	r.Header.Set("X-Actor-Id", "SECRET")
	r.Header.Set("X-Interaction-Id", "SECRET")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	checkProblem(t, w, 400, map[string]string{"header:X-Actor-Id": "digits", "header:X-Interaction-Id": "digits", "header:X-Operation-Kind": "required"})
}
func TestBusinessLocations(t *testing.T) {
	for _, tc := range []struct {
		err         error
		key, reason string
	}{
		{domain.Fail("invalid_input", "to", "Range must be 1 to 62 days"), "query:to", "62 days"},
		{domain.Fail("invalid_input", "date", "Invalid calendar date"), "path:date", "calendar date"},
		{domain.Fail("invalid_input", "lastDoneAt", "Invalid timestamp"), "body:/patch/lastDoneAt", "timestamp"},
		{domain.DuplicateName("existing"), "body:/name", "Duplicate name"},
		{domain.Fail("invalid_input", "kind", "Invalid initialization request"), "body:/enableLog", "list"},
		{domain.Fail("invalid_input", "view", "Invalid task card view"), "body:/page", "zero"},
		{domain.Fail("invalid_input", "view", "Invalid inventory card view"), "path:targetId", "channelId"},
	} {
		w := httptest.NewRecorder()
		writeFailure(w, tc.err, slog.Default(), "")
		checkProblem(t, w, 422, map[string]string{tc.key: tc.reason})
		if tc.key == "body:/name" && (!strings.Contains(w.Body.String(), `"reason":"duplicate_name"`) || !strings.Contains(w.Body.String(), `"target":"existing"`)) {
			t.Fatal(w.Body.String())
		}
	}
}

func TestMenuBatchProblems(t *testing.T) {
	h, err := NewBusinessRoutes(&application.Service{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/v1/nursery-menus/batch", strings.NewReader(`{"items":[{"date":"2026-02-30","lunch":"SECRET","snackIngredients":"x"},{"date":"2026-03-01","snackIngredients":"SECRET","lunch":"a"}]}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	checkProblem(t, w, 422, map[string]string{"body:/items/0/date": "calendar date", "body:/items/0/snackIngredients": "require a dish", "body:/items/1/snackIngredients": "require a dish"})
}

func TestIndexedBusinessProblems(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		err     error
		want    map[string]string
	}{
		{"POST /v1/reminders/{channelId}/tasks", domain.ValidateConsumption([]domain.InventoryConsumption{{InventoryID: "a"}, {InventoryID: "a"}, {}}), map[string]string{"body:/inventoryItems/1/inventoryId": "duplicate", "body:/inventoryItems/2/inventoryId": "duplicate"}},
		{"POST /v1/lists/{channelId}/save", domain.ValidateListItems([]domain.ListItem{{Name: ""}, {Name: "a"}, {Name: "a"}}), map[string]string{"body:/items/0/name": "Empty", "body:/items/2/name": "Duplicate"}},
		{"POST /v1/inventories/{channelId}/bulk", (&domain.InventoryCatalog{Items: []domain.InventoryItem{{ID: "1", Name: "a"}, {ID: "2", Name: "b"}}}).Update([]domain.InventoryItem{{ID: "2", Name: ""}}), map[string]string{"body:/items/0/name": "blank"}},
	} {
		w := httptest.NewRecorder()
		writeFailure(w, tc.err, slog.Default(), tc.pattern)
		checkProblem(t, w, 422, tc.want)
	}
}
func TestMultiplePathProblems(t *testing.T) {
	h, err := NewBusinessRoutes(nil, nil, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/inventories/~!/items/~SECRET!", nil))
	checkProblem(t, w, 400, map[string]string{"path:channelId": "base64url", "path:id": "base64url"})
}

func TestIndependentBusinessFields(t *testing.T) {
	bad := "2026-02-30T00:00:00.000Z"
	_, err := inputTaskPatch(api.TaskPatch{NextDueAt: &bad, LastDoneAt: nullable.NewNullableWithValue(bad)})
	w := httptest.NewRecorder()
	writeFailure(w, err, slog.Default(), "PATCH /v1/reminders/{channelId}/tasks/{id}")
	checkProblem(t, w, 422, map[string]string{"body:/patch/lastDoneAt": "timestamp", "body:/patch/nextDueAt": "timestamp"})
}

func TestBothRangeDatesInvalid(t *testing.T) {
	h, err := NewBusinessRoutes(&application.Service{}, nil, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/nursery-menus?from=2026-02-30&to=2026-02-31", nil))
	checkProblem(t, w, 422, map[string]string{"query:from": "calendar date", "query:to": "calendar date"})
}
