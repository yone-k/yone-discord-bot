package httptransport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
	api "github.com/yone-k/yone-discord-bot/backend/internal/transport/http/generated"
)

// ValidateRoutes enforces the generated contract before any business operation.
// Authentication is performed by NewHandler before this middleware is entered.
func ValidateRoutes(next http.Handler, onReject ...func(*http.Request, string, api.ApiError)) (http.Handler, error) {
	spec, err := api.GetSwagger()
	if err != nil {
		return nil, err
	}
	router, err := legacy.NewRouter(spec)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, params, err := router.FindRoute(r)
		if err != nil {
			writeProblem(w, 404, api.ApiError{Code: api.ApiErrorCodeNotFound})
			return
		}
		var body []byte
		reject := func(status int, response api.ApiError) {
			if len(onReject) > 0 && r.Method != http.MethodGet && r.Method != http.MethodHead && params["channelId"] != "" && matchesBusinessCall(route.Operation.OperationID, r.Header.Get("X-Operation-Kind"), params, body) {
				onReject[0](r, params["channelId"], response)
			}
			writeProblem(w, status, response)
		}
		if r.Body != nil {
			body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
			if err != nil || (len(body) > 0 && !json.Valid(body)) {
				reject(400, invalidInput(violation("body", "", "Expected one valid JSON document.")))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		err = openapi3filter.ValidateRequest(r.Context(), &openapi3filter.RequestValidationInput{
			Request: r, PathParams: params, Route: route,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc, MultiError: true, SkipSettingDefaults: true},
		})
		if err != nil {
			reject(validationProblem(spec, err))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !matchesBusinessCall(route.Operation.OperationID, r.Header.Get("X-Operation-Kind"), params, body) {
			writeProblem(w, 400, invalidInput(violation("header", "X-Operation-Kind", "The operation kind does not match this request.")))
			return
		}
		next.ServeHTTP(w, r)
	}), nil
}

func validationProblem(spec *openapi3.T, err error) (int, api.ApiError) {
	status := 422
	var issues []api.InputViolation
	var target *string
	var visit func(error, string, string)
	visit = func(cause error, in, location string) {
		switch e := cause.(type) {
		case openapi3.MultiError:
			for _, child := range e {
				visit(child, in, location)
			}
			return
		case *openapi3filter.RequestError:
			if p := e.Parameter; p != nil {
				in, location = p.In, p.Name
			}
			visit(e.Err, in, location)
			return
		case *openapi3.SchemaError:
			if in == "body" {
				for _, key := range e.JSONPointer() {
					location += "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
				}
			}
			// Nullable fields wrap their constraint in allOf. Library text and
			// format errors can contain the rejected value.
			if e.SchemaField == "allOf" && e.Origin != nil {
				visit(e.Origin, in, location)
				return
			}
			detail, structural := schemaDetail(spec, e)
			if structural {
				status = 400
			}
			if e.SchemaField == "pattern" && e.Schema == spec.Components.Schemas["Quantity"].Value {
				s := "quantity"
				target = &s
			}
			issues = append(issues, violation(in, location, detail))
			return
		}
		if child := errors.Unwrap(cause); child != nil {
			visit(child, in, location)
			return
		}
		status = 400
		detail := "The parameter cannot be decoded."
		switch {
		case errors.Is(cause, openapi3filter.ErrInvalidRequired):
			detail = "This input is required."
		case errors.Is(cause, openapi3filter.ErrInvalidEmptyValue):
			detail = "This input cannot be empty."
		case in == "body":
			detail = "Expected a JSON body with Content-Type application/json."
		}
		issues = append(issues, violation(in, location, detail))
	}
	visit(err, "body", "")
	p := invalidInput(issues...)
	p.Target = target
	return status, p
}

func schemaDetail(spec *openapi3.T, e *openapi3.SchemaError) (string, bool) {
	s := e.Schema
	switch e.SchemaField {
	case "required":
		return "This field is required.", true
	case "type":
		if types := s.Type.Slice(); len(types) > 0 {
			return "Expected JSON type " + strings.Join(types, " or ") + ".", true
		}
		return "The value has the wrong JSON type.", true
	case "minimum":
		return fmt.Sprintf("Must be at least %g.", *s.Min), false
	case "maximum":
		return fmt.Sprintf("Must be at most %g.", *s.Max), false
	case "minLength":
		return fmt.Sprintf("Must contain at least %d character(s).", s.MinLength), false
	case "maxLength":
		return fmt.Sprintf("Must contain at most %d character(s).", *s.MaxLength), false
	case "minItems":
		return fmt.Sprintf("Must contain at least %d item(s).", s.MinItems), true
	case "maxItems":
		return fmt.Sprintf("Must contain at most %d item(s).", *s.MaxItems), true
	case "enum":
		return "Select one of the allowed values.", false
	case "format":
		return "Expected format " + s.Format + ".", false
	case "pattern":
		schemas := spec.Components.Schemas
		switch s {
		case schemas["Quantity"].Value:
			return "Expected a nonnegative decimal.", false
		case schemas["Revision"].Value:
			return "Expected decimal digits only.", false
		case schemas["BusinessTime"].Value:
			return "Expected a 24-hour time in HH:mm format.", false
		case schemas["BusinessDate"].Value:
			return "Expected a date in YYYY-MM-DD format.", false
		case schemas["Timestamp"].Value:
			return "Expected an RFC3339 timestamp with milliseconds.", false
		}
		return "The value does not match the required pattern.", false
	}
	return "The input does not match the required structure.", true
}
