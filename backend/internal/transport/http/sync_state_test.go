package httptransport

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yone-k/yone-discord-bot/backend/internal/application"
	"github.com/yone-k/yone-discord-bot/backend/internal/domain"
)

type syncRepository struct {
	application.Repository
	lists     []domain.List
	catalogs  []domain.InventoryCatalog
	reminders []domain.RemindChannelSettings
	tasks     map[string][]domain.RemindTask
}

func (r *syncRepository) Lists(context.Context) ([]domain.ListChannel, error) {
	return mapSlice(r.lists, func(l domain.List) domain.ListChannel { return l.Channel }), nil
}
func (r *syncRepository) Catalogs(context.Context) ([]domain.InventoryChannel, error) {
	return mapSlice(r.catalogs, func(c domain.InventoryCatalog) domain.InventoryChannel { return c.Channel }), nil
}
func (r *syncRepository) RemindChannels(context.Context) ([]domain.RemindChannelSettings, error) {
	return r.reminders, nil
}
func (r *syncRepository) GetList(_ context.Context, id string, _ bool) (*domain.List, error) {
	for i := range r.lists {
		if r.lists[i].Channel.ChannelID == id {
			return &r.lists[i], nil
		}
	}
	return nil, nil
}
func (r *syncRepository) GetCatalog(_ context.Context, id string, _ bool) (*domain.InventoryCatalog, error) {
	for i := range r.catalogs {
		if r.catalogs[i].Channel.ChannelID == id {
			return &r.catalogs[i], nil
		}
	}
	return nil, nil
}
func (r *syncRepository) Tasks(_ context.Context, id string, _ bool) ([]domain.RemindTask, error) {
	return r.tasks[id], nil
}

func TestSyncStateTracksOnlyChangedChannels(t *testing.T) {
	r := &syncRepository{tasks: map[string][]domain.RemindTask{}}
	store := &handlerStore{repository: r}
	check := func(context.Context) error { return nil }
	routes, err := NewBusinessRoutes(application.New(store, nil, nil), check, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(Config{Token: "test-token", Check: check, Routes: routes})
	if err != nil {
		t.Fatal(err)
	}
	request := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/sync-state", nil)
		req.Header.Set("Authorization", token)
		req.Header.Set("X-Core-Timeout-Ms", "2000")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	if w := request(""); w.Code != 401 {
		t.Fatalf("without bearer: %d", w.Code)
	}
	read := func() map[string]string {
		t.Helper()
		w := request("Bearer test-token")
		if w.Code != 200 {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		var state map[string][]struct {
			ChannelID string `json:"channelId"`
			Version   string `json:"version"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		if len(state) != 3 {
			t.Fatal(state)
		}
		versions := map[string]string{}
		for _, kind := range []string{"lists", "inventories", "reminders"} {
			if state[kind] == nil {
				t.Fatalf("missing array %s", kind)
			}
			for _, entry := range state[kind] {
				key := kind + "/" + entry.ChannelID
				if entry.Version == "" || versions[key] != "" {
					t.Fatalf("missing version or duplicate %s", key)
				}
				versions[key] = entry.Version
			}
		}
		return versions
	}
	if len(read()) != 0 {
		t.Fatal("expected empty state")
	}
	for _, id := range []string{"1", "2"} {
		settings := domain.ChannelSettings{ChannelID: id, ListTitle: "title"}
		r.lists = append(r.lists, domain.List{Channel: domain.ListChannel{ChannelSettings: settings}})
		r.catalogs = append(r.catalogs, domain.InventoryCatalog{Channel: domain.InventoryChannel{ChannelSettings: settings}})
		r.reminders = append(r.reminders, domain.RemindChannelSettings{ChannelSettings: settings})
	}
	before := read()
	if len(before) != 6 || !maps.Equal(before, read()) {
		t.Fatal("unstable or incomplete state", before)
	}
	changed := func(kind string) {
		t.Helper()
		after := read()
		key := kind + "/1"
		if before[key] == "" || after[key] == "" || before[key] == after[key] {
			t.Fatalf("expected change to %s", key)
		}
		before[key] = after[key]
		if !maps.Equal(before, after) {
			t.Fatalf("unrelated change: %v -> %v", before, after)
		}
		before = after
	}
	now := time.Now().UTC()
	l := &r.lists[0]
	l.Channel.ListTitle = "new"
	changed("lists")
	l.Items = []domain.ListItem{{ID: "a"}, {ID: "b"}}
	changed("lists")
	l.Items[0].Name = "new"
	changed("lists")
	l.Items[0].LastNotifiedAt = &now
	changed("lists")
	l.Items[0], l.Items[1] = l.Items[1], l.Items[0]
	changed("lists")
	l.Items = l.Items[:1]
	changed("lists")
	c := &r.catalogs[0]
	c.Channel.DefaultCategory = "new"
	changed("inventories")
	c.Items = []domain.InventoryItem{{ID: "a"}, {ID: "b"}}
	changed("inventories")
	c.Items[0].Stock, _ = domain.ParseQuantity("1.234567890123456789")
	changed("inventories")
	c.Items[0], c.Items[1] = c.Items[1], c.Items[0]
	changed("inventories")
	c.Items = c.Items[:1]
	changed("inventories")
	r.reminders[0].ListTitle = "new"
	changed("reminders")
	tasks := []domain.RemindTask{{ID: "a"}, {ID: "b"}}
	r.tasks["1"] = tasks
	changed("reminders")
	tasks[0].Title = "new"
	changed("reminders")
	tasks[0].NextDueAt = now
	changed("reminders")
	tasks[0].LastRemindDueAt = &now
	changed("reminders")
	tasks[0].OverdueNotifyCount++
	changed("reminders")
	tasks[0].LastOverdueNotifiedAt = &now
	changed("reminders")
	tasks[0], tasks[1] = tasks[1], tasks[0]
	changed("reminders")
	r.tasks["1"] = tasks[:1]
	changed("reminders")
	r.lists = r.lists[1:]
	delete(before, "lists/1")
	if !maps.Equal(before, read()) || store.writes != 0 {
		t.Fatal("unexpected state after channel removal or write during sync")
	}
}
