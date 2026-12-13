package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"
)

type API struct {
	Store       Store
	Credentials []Credential
}

func (api API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		var ready bool
		err := api.Store.DB.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM tender)").Scan(&ready)
		if err != nil || !ready {
			send(w, 503, map[string]string{"error": "unavailable"})
			return
		}
		send(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/session", api.authorize("", func(w http.ResponseWriter, _ *http.Request, actor Actor) {
		send(w, 200, actor)
	}))
	mux.HandleFunc("GET /v1/tenders", func(w http.ResponseWriter, r *http.Request) {
		tenders, err := api.Store.Tenders(r.Context())
		respond(w, 200, tenders, err)
	})
	mux.HandleFunc("POST /v1/tenders/{id}/bids", api.authorize("bidder", api.submit))
	mux.HandleFunc("GET /v1/tenders/{id}/receipt", api.authorize("bidder", api.receipt))
	mux.HandleFunc("GET /v1/tenders/{id}/review", api.authorize("reviewer", api.review))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (api API) authorize(role string, handler func(http.ResponseWriter, *http.Request, Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := authenticate(api.Credentials, r.Header.Get("Authorization"))
		if actor.ID == "" {
			send(w, 401, map[string]string{"error": "unauthorized"})
			return
		}
		if role != "" && actor.Role != role {
			respond(w, 0, nil, ErrDenied)
			return
		}
		handler(w, r, actor)
	}
}

func send(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func respond(w http.ResponseWriter, success int, value any, err error) {
	if err == nil {
		send(w, success, value)
		return
	}
	status, code := 503, "unavailable"
	switch {
	case errors.Is(err, ErrInvalid):
		status, code = 400, err.Error()
	case errors.Is(err, ErrMissing):
		status, code = 404, err.Error()
	case errors.Is(err, ErrClosed), errors.Is(err, ErrRepeat):
		status, code = 409, err.Error()
	case errors.Is(err, ErrLocked):
		status, code = 423, err.Error()
	case errors.Is(err, ErrDenied):
		status, code = 403, err.Error()
	default:
		slog.Warn("bid room storage unavailable")
	}
	send(w, status, map[string]string{"error": code})
}

func (api API) submit(w http.ResponseWriter, r *http.Request, actor Actor) {
	var input Bid
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12_288))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		respond(w, 0, nil, ErrInvalid)
		return
	}
	receipt, created, err := api.Store.Submit(r.Context(), r.PathValue("id"), actor.ID, input)
	status := 200
	if created {
		status = 201
	}
	respond(w, status, receipt, err)
}

func (api API) receipt(w http.ResponseWriter, r *http.Request, actor Actor) {
	receipt, err := api.Store.Receipt(r.Context(), r.PathValue("id"), actor.ID)
	respond(w, 200, receipt, err)
}

func (api API) review(w http.ResponseWriter, r *http.Request, actor Actor) {
	proposals, err := api.Store.Review(r.Context(), r.PathValue("id"), actor.ID)
	respond(w, 200, proposals, err)
}
