package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"potok/catalog/internal/service"
	"potok/pkg/httpx"
)

type Handler struct {
	svc   *service.Service
	ready func(context.Context) error
}

func New(svc *service.Service, ready func(context.Context) error) *Handler {
	return &Handler{svc: svc, ready: ready}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.AccessLog, httpx.Recover)

	r.Get("/healthz", httpx.Healthz)
	r.Get("/readyz", httpx.Readyz(h.ready))

	r.Route("/videos", func(r chi.Router) {
		r.Get("/", h.list)
		r.With(httpx.RequireUser).Post("/", h.create)
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Post("/view", h.view)
			r.Group(func(r chi.Router) {
				r.Use(httpx.RequireUser)
				r.Patch("/", h.update)
				r.Delete("/", h.delete)
				r.Put("/like", h.like(true))
				r.Delete("/like", h.like(false))
			})
		})
	})

	r.Route("/me", func(r chi.Router) {
		r.Use(httpx.RequireUser)
		r.Get("/videos", h.mine)
		r.Get("/history", h.history)
		r.Put("/history/{id}", h.saveProgress)
	})

	r.Route("/internal/videos/{id}", func(r chi.Router) {
		r.Get("/", h.internalGet)
		r.Patch("/status", h.internalSetStatus)
	})
	return r
}

func paging(r *http.Request) (limit, offset int) {
	limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ = strconv.Atoi(r.URL.Query().Get("offset"))
	return limit, offset
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	limit, offset := paging(r)
	q := r.URL.Query()
	page, err := h.svc.ListPublic(r.Context(), q.Get("q"), q.Get("owner_id"), limit, offset)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in service.CreateInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.Create(r.Context(), httpx.UserID(r), r.Header.Get(httpx.HeaderUserName), in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Get(r.Context(), chi.URLParam(r, "id"), httpx.UserID(r))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in service.UpdateInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.Update(r.Context(), chi.URLParam(r, "id"), httpx.UserID(r), in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "id"), httpx.UserID(r)); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) view(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RegisterView(r.Context(), chi.URLParam(r, "id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) like(liked bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := h.svc.SetLike(r.Context(), chi.URLParam(r, "id"), httpx.UserID(r), liked)
		if err != nil {
			httpx.Fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, res)
	}
}

func (h *Handler) mine(w http.ResponseWriter, r *http.Request) {
	limit, offset := paging(r)
	page, err := h.svc.ListMine(r.Context(), httpx.UserID(r), limit, offset)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	limit, offset := paging(r)
	page, err := h.svc.History(r.Context(), httpx.UserID(r), limit, offset)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}

func (h *Handler) saveProgress(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PositionSec int `json:"position_sec"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.SaveProgress(r.Context(), chi.URLParam(r, "id"), httpx.UserID(r), in.PositionSec); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) internalGet(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.InternalGet(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) internalSetStatus(w http.ResponseWriter, r *http.Request) {
	var in service.StatusInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.SetStatus(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}
