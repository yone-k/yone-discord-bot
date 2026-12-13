package httptransport

import (
	"encoding/json"
	"net/http"
	"strings"

	api "github.com/yone-k/yone-discord-bot/backend/internal/transport/http/generated"
)

func violation(in, location, detail string) api.InputViolation {
	v := api.InputViolation{In: api.InputViolationIn(in), Detail: detail}
	if in == "body" {
		v.Pointer = &location
	} else {
		v.Name = &location
	}
	return v
}

func invalidInput(issues ...api.InputViolation) api.ApiError {
	detail := "Multiple inputs are invalid. See errors for details."
	if len(issues) == 1 {
		detail = issues[0].Detail
	}
	return api.ApiError{Code: api.ApiErrorCodeInvalidInput, Detail: detail, Errors: &issues}
}

func writeProblem(w http.ResponseWriter, status int, p api.ApiError) {
	p.Type = api.ApiErrorTypeAboutBlank
	p.Title = http.StatusText(status)
	p.Status = int32(status)
	if p.Detail == "" {
		p.Detail = map[int]string{
			401: "A valid bearer token is required.",
			404: "The requested resource was not found.",
			409: "The operation conflicts with the current state.",
			500: "The request could not be completed.",
			503: "The service is temporarily unavailable.",
		}[status]
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

func bindingProblem(w http.ResponseWriter, _ *http.Request, err error) {
	var name string
	detail := "The parameter has an invalid format."
	switch e := err.(type) {
	case *api.RequiredHeaderError:
		name = e.ParamName
		detail = "This header is required."
	case *api.RequiredParamError:
		name = e.ParamName
		detail = "This parameter is required."
	case *api.TooManyValuesForParamError:
		name = e.ParamName
		detail = "Supply this parameter only once."
	case *api.InvalidParamFormatError:
		name = e.ParamName
	case *api.UnmarshalingParamError:
		name = e.ParamName
	default:
		writeProblem(w, 400, invalidInput(violation("body", "", "The request cannot be decoded.")))
		return
	}
	in := "query"
	if strings.HasPrefix(name, "X-") {
		in = "header"
	} else if name == "channelId" || name == "id" || name == "jobId" || name == "targetId" || name == "targetKind" || name == "date" {
		in = "path"
	}
	writeProblem(w, 400, invalidInput(violation(in, name, detail)))
}

func bodyBindingProblem(w http.ResponseWriter, _ *http.Request, err error) {
	pointer := ""
	if e, ok := err.(*json.UnmarshalTypeError); ok && e.Field != "" {
		pointer = "/" + strings.ReplaceAll(e.Field, ".", "/")
	}
	writeProblem(w, 400, invalidInput(violation("body", pointer, "The JSON value does not match the expected type.")))
}
