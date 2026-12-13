package httptransport

import (
	"github.com/yone-k/yone-discord-bot/backend/internal/application"
	api "github.com/yone-k/yone-discord-bot/backend/internal/transport/http/generated"
	"net/http"
	"strings"
)

// This boundary preserves the actor through generated handlers and their error
// callback. Required-header policy is declared separately by each API contract.
func withOutputActorHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actors, kinds, interactions := r.Header.Values("X-Actor-Id"), r.Header.Values("X-Operation-Kind"), r.Header.Values("X-Interaction-Id")
		if len(actors) == 0 && len(kinds) == 0 && len(interactions) == 0 && !requiresOutputActor(r) {
			next.ServeHTTP(w, r)
			return
		}
		var issues []api.InputViolation
		for _, name := range []string{"X-Actor-Id", "X-Operation-Kind", "X-Interaction-Id"} {
			values := r.Header.Values(name)
			switch {
			case len(values) == 0 && name != "X-Interaction-Id":
				issues = append(issues, violation("header", name, "This header is required."))
			case len(values) > 1:
				issues = append(issues, violation("header", name, "Supply this header only once."))
			case len(values) == 1 && name != "X-Operation-Kind" && !outputActorIDPattern.MatchString(values[0]):
				issues = append(issues, violation("header", name, "Expected decimal digits only."))
			}
		}
		if len(issues) > 0 {
			writeProblem(w, 400, invalidInput(issues...))
			return
		}
		var interaction *string
		if len(interactions) == 1 {
			interaction = &interactions[0]
		}
		ctx, err := outputActorContext(r.Context(), actors[0], api.OutputOperationKind(kinds[0]), interaction)
		if err != nil {
			writeProblem(w, 400, invalidInput(violation("header", "X-Operation-Kind", "Select an allowed operation kind.")))
			return
		}
		if isAuxiliaryOutputCall(r, kinds[0]) {
			ctx = application.WithAuxiliaryOutputOperation(ctx)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isAuxiliaryOutputCall(r *http.Request, operation string) bool {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if r.Method == http.MethodPost && len(parts) == 4 && parts[0] == "v1" && parts[1] == "inventories" && parts[3] == "resolve" {
		return operation == "AddRemindListCommand" || operation == "RemindTaskInventoryModalHandler"
	}
	if r.Method != http.MethodPut && r.Method != http.MethodPatch {
		return false
	}
	if len(parts) != 3 || parts[0] != "v1" {
		return false
	}
	switch parts[1] {
	case "lists":
		return operation == "InitListCommand"
	case "inventories":
		return operation == "InitInventoryCommand"
	case "reminders":
		return operation == "InitRemindListCommand" || operation == "RemindTaskAddModalHandler" || operation == "AddRemindListCommand"
	}
	return false
}

func requiresOutputActor(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return false
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "v1" {
		return false
	}
	return parts[1] == "outputs" || parts[1] == "lists" || parts[1] == "inventories" || parts[1] == "reminders"
}
