package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/gorilla/mux"
	"github.com/mailru/easyjson"
	"github.com/mailru/easyjson/jlexer"
)

type onlineconfService interface {
	CheckFlag(context.Context, int, int32) (bool, error)
	History(context.Context, int) ([]domain.OnlineconfChange, error)
	Create(context.Context, int32, domain.OnlineconfEntry) (domain.OnlineconfEntry, error)
	Update(context.Context, int32, int, domain.OnlineconfPatch) (domain.OnlineconfEntry, error)
	Search(context.Context, domain.OnlineconfFilter) ([]domain.OnlineconfEntry, error)
	Delete(context.Context, int32, int) error
}

type onlineconfHandler struct {
	service onlineconfService
}

func NewOnlineconfRouter(service onlineconfService) http.Handler {
	r := mux.NewRouter()
	h := &onlineconfHandler{service: service}
	r.HandleFunc("/v1/entries", h.search).Methods(http.MethodGet)
	return http.TimeoutHandler(r, requestTimeout, `{"error":"request timeout"}`)
}

func onlineconfBody(r *http.Request, dst easyjson.Unmarshaler) error {
	if err := readSingleJSON(r.Body, dst); err != nil {
		return domain.ErrInvalidOnlineconf
	}
	return nil
}

func onlineconfResponse(w http.ResponseWriter, r *http.Request, status int, data easyjson.Marshaler, err error) {
	if err != nil {
		var code, message string
		switch {
		case errors.Is(err, domain.ErrInvalidOnlineconf):
			status, code, message = 400, "invalid_request", "Недопустимые параметры запроса."
		case errors.Is(err, domain.ErrOnlineconfMissing):
			status, code, message = 404, "entry_not_found", "Запись не найдена."
		case errors.Is(err, domain.ErrOnlineconfExists):
			status, code, message = 409, "entry_conflict", "Имя уже занято в этом скоупе."
		default:
			slog.ErrorContext(r.Context(), "onlineconf request failed", "err", err)
			status, code, message = 500, "internal_error", "Не удалось выполнить операцию."
		}
		data = onlineconfErrorJSON{
			Error: onlineconfErrorDetail{
				Code:    code,
				Message: message,
			},
		}
	}
	writeJSON(r.Context(), w, status, data)
}

func (h *onlineconfHandler) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var body entryCreateRequest
	if err := onlineconfBody(r, &body); err != nil {
		onlineconfResponse(w, r, 0, nil, err)
		return
	}
	entry, err := h.service.Create(r.Context(), userIDFromContext(r.Context()), domain.OnlineconfEntry{Scope: body.Scope, Name: body.Name, Kind: body.Kind, Value: body.Value})
	onlineconfResponse(w, r, http.StatusCreated, onlineconfEntryJSON(entry), err)
}

func patchString(raw json.RawMessage) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	l := jlexer.Lexer{Data: raw}
	value := l.String()
	l.Consumed()
	if l.Error() != nil {
		return nil, domain.ErrInvalidOnlineconf
	}
	return &value, nil
}

func (h *onlineconfHandler) update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 32)
	if err != nil || id <= 0 {
		onlineconfResponse(w, r, 0, nil, domain.ErrInvalidOnlineconf)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var body entryPatchRequest
	if err := onlineconfBody(r, &body); err != nil {
		onlineconfResponse(w, r, 0, nil, err)
		return
	}
	scope, scopeErr := patchString(body.Scope)
	name, nameErr := patchString(body.Name)
	if scopeErr != nil || nameErr != nil {
		onlineconfResponse(w, r, 0, nil, domain.ErrInvalidOnlineconf)
		return
	}
	entry, err := h.service.Update(r.Context(), userIDFromContext(r.Context()), int(id), domain.OnlineconfPatch{Scope: scope, Name: name, Value: body.Value})
	onlineconfResponse(w, r, http.StatusOK, onlineconfEntryJSON(entry), err)
}

func (h *onlineconfHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 32)
	if err != nil || id <= 0 {
		onlineconfResponse(w, r, 0, nil, domain.ErrInvalidOnlineconf)
		return
	}
	if err := h.service.Delete(r.Context(), userIDFromContext(r.Context()), int(id)); err != nil {
		onlineconfResponse(w, r, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *onlineconfHandler) search(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		onlineconfResponse(w, r, 0, nil, domain.ErrInvalidOnlineconf)
		return
	}
	for key, values := range query {
		if (key != "scope" && key != "kind" && key != "name") || len(values) != 1 {
			onlineconfResponse(w, r, 0, nil, domain.ErrInvalidOnlineconf)
			return
		}
	}
	filter := domain.OnlineconfFilter{Name: query.Get("name")}
	if query.Has("scope") {
		scope := query.Get("scope")
		filter.Scope = &scope
	}
	if query.Has("kind") {
		kind := query.Get("kind")
		filter.Kind = &kind
	}
	entries, err := h.service.Search(r.Context(), filter)
	onlineconfResponse(w, r, http.StatusOK, onlineconfEntriesJSON(entries), err)

}

func (h *onlineconfHandler) history(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 32)
	if err != nil || id < 1 {
		onlineconfResponse(w, r, 0, nil, domain.ErrInvalidOnlineconf)
		return
	}
	changes, err := h.service.History(r.Context(), int(id))
	onlineconfResponse(w, r, http.StatusOK, onlineconfHistoryJSON(changes), err)
}

func (h *onlineconfHandler) checkFlag(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 32)
	userID, userErr := strconv.ParseInt(r.URL.Query().Get("user_id"), 10, 32)
	if err != nil || userErr != nil || id <= 0 || userID <= 0 {
		onlineconfResponse(w, r, 0, nil, domain.ErrInvalidOnlineconf)
		return
	}
	enabled, err := h.service.CheckFlag(r.Context(), int(id), int32(userID))
	onlineconfResponse(w, r, http.StatusOK, flagJSON{Enabled: enabled}, err)
}
