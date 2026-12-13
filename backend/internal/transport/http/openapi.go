package httptransport

import (
	"context"
	_ "embed"
	"net/http"

	api "github.com/yone-k/yone-discord-bot/backend/internal/transport/http/generated"
)

type openAPIDocument []byte

//go:embed generated/openapi.json
var openAPIJSON openAPIDocument

func (h *Handler) GetOpenAPI(context.Context, api.GetOpenAPIRequestObject) (api.GetOpenAPIResponseObject, error) {
	return openAPIJSON, nil
}

func (doc openAPIDocument) VisitGetOpenAPIResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	_, err := w.Write(doc)
	return err
}
