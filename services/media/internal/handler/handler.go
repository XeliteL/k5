package handler

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"potok/media/internal/service"
	"potok/pkg/apperr"
	"potok/pkg/httpx"
)

type Handler struct {
	svc            *service.Service
	maxUploadBytes int64
	ready          []func(context.Context) error
}

func New(svc *service.Service, maxUploadBytes int64, ready ...func(context.Context) error) *Handler {
	return &Handler{svc: svc, maxUploadBytes: maxUploadBytes, ready: ready}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.AccessLog, httpx.Recover)

	r.Get("/healthz", httpx.Healthz)
	r.Get("/readyz", httpx.Readyz(h.ready...))

	r.With(httpx.RequireUser).Post("/media/uploads/{videoID}", h.upload)
	r.Get("/media/{videoID}/*", h.stream)

	r.Delete("/internal/media/{videoID}", h.internalDelete)
	return r
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		httpx.Fail(w, r, apperr.Invalid("ожидается multipart/form-data с полем file"))
		return
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			httpx.Fail(w, r, apperr.Invalid("в запросе нет поля file"))
			return
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				httpx.Fail(w, r, apperr.TooLarge("файл превышает допустимый размер"))
				return
			}
			httpx.Fail(w, r, apperr.Invalid("некорректное тело запроса"))
			return
		}
		if part.FormName() != "file" {
			continue
		}
		res, err := h.svc.Upload(r.Context(), chi.URLParam(r, "videoID"), httpx.UserID(r),
			part.Header.Get("Content-Type"), part)
		if err != nil {
			httpx.Fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusAccepted, res)
		return
	}
}

func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.Open(r.Context(), chi.URLParam(r, "videoID"), chi.URLParam(r, "*"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	defer f.Content.Close()

	w.Header().Set("Content-Type", f.ContentType)
	if f.Immutable {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=60")
	}
	http.ServeContent(w, r, "", f.ModTime, f.Content)
}

func (h *Handler) internalDelete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "videoID")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
