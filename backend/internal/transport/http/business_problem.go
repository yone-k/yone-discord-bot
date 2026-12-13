package httptransport

import (
	"errors"
	"fmt"
	"strings"

	"github.com/yone-k/yone-discord-bot/backend/internal/domain"
	api "github.com/yone-k/yone-discord-bot/backend/internal/transport/http/generated"
)

func businessProblem(err error, pattern string) api.ApiError {
	var items domain.ItemErrors
	if !errors.As(err, &items) {
		return invalidInput(businessViolations(err, pattern, "")...)
	}
	issues := make([]api.InputViolation, 0, len(items))
	for _, item := range items {
		prefix := ""
		switch {
		case strings.HasSuffix(pattern, "/bulk"), strings.HasSuffix(pattern, "/batch"), strings.HasSuffix(pattern, "/save"), strings.HasSuffix(pattern, "/apply"), strings.HasSuffix(pattern, "/inventory-settings"):
			prefix = fmt.Sprintf("/items/%d", item.Index)
		case strings.HasSuffix(pattern, "/complete"):
			prefix = fmt.Sprintf("/consumeOverrides/%d", item.Index)
		case strings.HasSuffix(pattern, "/tasks"):
			prefix = fmt.Sprintf("/inventoryItems/%d", item.Index)
		}
		issues = append(issues, businessViolations(item.Cause, pattern, prefix)...)
	}
	return invalidInput(issues...)
}

func businessViolations(err error, pattern, prefix string) []api.InputViolation {
	var joined interface{ Unwrap() []error }
	var issues []api.InputViolation
	causes := []error{err}
	if errors.As(err, &joined) {
		causes = joined.Unwrap()
	}
	for _, cause := range causes {
		var failure *domain.Error
		if errors.As(cause, &failure) && failure.Code == domain.CodeInvalidInput {
			issues = append(issues, businessViolation(failure, pattern, prefix))
		}
	}
	return issues
}

// Targets can be user-supplied IDs or names. Only public rules and known
// contract fields may contribute to the new problem members.
func businessViolation(b *domain.Error, pattern, prefix string) api.InputViolation {
	body := func(pointer string) api.InputViolation { return violation("body", prefix+pointer, b.Message+".") }
	switch b.Message {
	case "Path and body channel IDs must match", "Channel cannot change":
		return body("/channelId")
	case "Invalid channel settings":
		if !outputActorIDPattern.MatchString(b.Target) {
			return violation("path", "channelId", "Expected a Discord ID containing only digits.")
		}
		return violation("body", "/listTitle", "The list title cannot be blank.")
	case "Category is required":
		return body("/defaultCategory")
	case "Duplicate name", "Empty name", "Inventory name is required", "Unexpected consumption name":
		return body("/name")
	case "Invalid calendar date":
		switch b.Target {
		case "from", "to":
			return violation("query", b.Target, b.Message+".")
		case "until":
			return body("/until")
		case "date":
			if prefix == "" {
				return violation("path", "date", b.Message+".")
			}
			return body("/date")
		}
	case "Range must be 1 to 62 days":
		return violation("query", "to", b.Message+".")
	case "Duplicate date":
		return body("/date")
	case "A batch must contain 1 to 62 menus", "Items are required":
		return body("/items")
	case "Dish is too long", "Ingredients are too long", "Ingredients require a dish":
		switch b.Target {
		case "lunch", "snack", "lunchIngredients", "snackIngredients":
			return body("/" + b.Target)
		}
	case "Lunch or snack is required", "The value violates a data constraint", "Invalid event identity or timestamp":
		return body("")
	case "Invalid timestamp", "Expected RFC3339 millisecond timestamp", "Completion date cannot be after the next deadline":
		switch b.Target {
		case "lastDoneAt", "nextDueAt":
			return body("/patch/" + b.Target)
		}
		return body("/occurredAt")
	case "Expected canonical nonnegative revision", "Revision exceeds bigint range", "Version cannot be incremented":
		if strings.HasSuffix(pattern, "/save") {
			return body("/expectedVersion")
		}
		return body("/expectedRevision")
	case "Reordering requires every item exactly once":
		return body("/ids")
	case "Invalid Discord ID":
		if strings.HasSuffix(pattern, "/inventory-link") {
			return body("/inventoryChannelId")
		}
		if strings.Contains(pattern, "/reminders/") {
			return body("/linkedInventoryChannelId")
		}
		return body("/channelId")
	case "Invalid output job ID":
		return violation("path", "jobId", b.Message+".")
	case "Invalid card target":
		return violation("path", "targetKind", b.Message+".")
	case "Invalid initialization request":
		return violation("body", "/enableLog", "Only list initialization accepts enableLog.")
	case "Invalid redraw kind":
		return body("/kind")
	case "Invalid inventory card view":
		return violation("path", "targetId", "Inventory targetId must match channelId.")
	case "Invalid task card view":
		return violation("body", "/page", "The task card page must be zero.")
	case "Invalid inventory card mode", "Invalid task card mode":
		return body("/mode")
	case "Invalid output operation", "Unknown output operation":
		return violation("header", "X-Operation-Kind", "Select an allowed operation kind.")
	case "Event actor does not match request context":
		return violation("body", "", "The actorId, operationKind and interactionId must match the corresponding headers.")
	case "Expected a nonnegative decimal":
		return body("/stock")
	case "Empty or duplicate inventory ID", "Duplicate update":
		return body("/id")
	case "Inventory name cannot be blank":
		return body("/name")
	case "Empty or duplicate inventory reference":
		return body("/inventoryId")
	case "Inventory is not linked":
		if strings.HasSuffix(pattern, "/tasks") {
			return body("/inventoryItems")
		}
		return violation("path", "channelId", b.Message+".")
	case "Consumption input is required", "Unexpected consumption reference":
		return body("/consumeOverrides")
	case "Invalid interval", "Invalid time", "Expected HH:mm", "Task ID and title are required", "Next deadline is outside supported calendar", "Invalid reminder period or count", "Invalid task timestamp":
		if strings.HasPrefix(pattern, "PATCH ") {
			prefix = "/patch"
		}
		switch b.Message {
		case "Invalid interval":
			return body("/intervalDays")
		case "Invalid time", "Expected HH:mm":
			return body("/timeOfDay")
		case "Task ID and title are required":
			return violation("body", prefix+"/title", "Task title cannot be blank.")
		default:
			return body("")
		}
	}
	return violation("body", prefix, "The input violates a business rule.")
}
