package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/christolx/cartlabs/internal/domain"
)

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return domain.ErrInvalid
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return domain.ErrInvalid
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(contractProblem(status, detail))
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalid):
		writeProblem(w, http.StatusBadRequest, "request is invalid")
	case errors.Is(err, domain.ErrUnauthorized):
		writeProblem(w, http.StatusUnauthorized, "credentials or session are invalid")
	case errors.Is(err, domain.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, domain.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "resource not found")
	case errors.Is(err, domain.ErrConflict):
		writeProblem(w, http.StatusConflict, "resource state conflicts with request")
	case errors.Is(err, domain.ErrRateLimited):
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, "too many requests")
	case errors.Is(err, domain.ErrUnavailable):
		writeProblem(w, http.StatusServiceUnavailable, "service temporarily unavailable")
	default:
		writeProblem(w, http.StatusInternalServerError, "internal server error")
	}
}

// respond writes value, converted to its contract type, with status, or the
// HTTP problem for err.
func respond[T, R any](w http.ResponseWriter, status int, value T, err error, convert func(T) (R, error)) {
	if err != nil {
		writeError(w, err)
		return
	}
	response, err := convert(value)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, status, response)
}

// respondItems is respond for list endpoints, wrapped as {"items": [...]}.
func respondItems[T, R any](w http.ResponseWriter, values T, err error, convert func(T) ([]R, error)) {
	respond(w, http.StatusOK, values, err, func(values T) (itemsResponse[R], error) {
		items, err := convert(values)
		return itemsResponse[R]{Items: items}, err
	})
}
