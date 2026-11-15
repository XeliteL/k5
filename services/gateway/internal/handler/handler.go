package handler

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"

	"potok/gateway/internal/model"
	"potok/pkg/httpx"
)

const apiPrefix = "/api/v1"

type TokenVerifier interface {
	Verify(ctx context.Context, token string) (model.Identity, error)
}

type Limiter interface {
	Allow(key string) bool
}

type Options struct {
	Routes         []model.Route
	Verifier       TokenVerifier
	Limiter        Limiter
	AllowedOrigins []string
	TrustProxy     bool
}

type Gateway struct {
	opts    Options
	proxies map[string]*httputil.ReverseProxy
}

func New(opts Options) *Gateway {
	g := &Gateway{opts: opts, proxies: map[string]*httputil.ReverseProxy{}}
	for _, route := range opts.Routes {
		g.proxies[route.Prefix] = newProxy(route)
	}
	return g
}

func newProxy(route model.Route) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(route.Upstream)
			pr.SetXForwarded()
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.ErrorContext(r.Context(), "сервис недоступен", "upstream", route.Name, "err", err,
				"request_id", httpx.RequestIDFrom(r.Context()))
			httpx.WriteProblem(w, r, http.StatusBadGateway, "сервис "+route.Name+" временно недоступен")
		},
	}
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httpx.Healthz)
	mux.HandleFunc("GET /readyz", httpx.Readyz())
	mux.Handle(apiPrefix+"/", g.cors(g.rateLimit(g.authenticate(http.HandlerFunc(g.proxy)))))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "маршрут не найден")
	})
	return httpx.RequestID(httpx.AccessLog(httpx.Recover(mux)))
}

func (g *Gateway) match(path string) (model.Route, bool) {
	for _, route := range g.opts.Routes {
		if path == route.Prefix || strings.HasPrefix(path, route.Prefix+"/") {
			return route, true
		}
	}
	return model.Route{}, false
}

func (g *Gateway) proxy(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, apiPrefix)
	route, ok := g.match(path)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "маршрут не найден")
		return
	}
	r.URL.Path = path
	r.URL.RawPath = ""
	g.proxies[route.Prefix].ServeHTTP(w, r)
}

func (g *Gateway) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Клиент не может подставить внутренние заголовки сам.
		r.Header.Del(httpx.HeaderUserID)
		r.Header.Del(httpx.HeaderUserName)

		if authz := r.Header.Get("Authorization"); authz != "" {
			token, ok := strings.CutPrefix(authz, "Bearer ")
			if !ok {
				httpx.WriteProblem(w, r, http.StatusUnauthorized, "ожидается схема Bearer")
				return
			}
			id, err := g.opts.Verifier.Verify(r.Context(), token)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				httpx.WriteProblem(w, r, http.StatusUnauthorized, "токен недействителен или просрочен")
				return
			}
			r.Header.Set(httpx.HeaderUserID, id.UserID)
			r.Header.Set(httpx.HeaderUserName, id.Name)
			r.Header.Del("Authorization")
		}
		next.ServeHTTP(w, r)
	})
}

func (g *Gateway) rateLimit(next http.Handler) http.Handler {
	if g.opts.Limiter == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Сегменты HLS запрашиваются пачками — лимит на них не распространяется.
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, apiPrefix+"/media/") {
			next.ServeHTTP(w, r)
			return
		}
		if !g.opts.Limiter.Allow(g.clientIP(r)) {
			w.Header().Set("Retry-After", "1")
			httpx.WriteProblem(w, r, http.StatusTooManyRequests, "слишком много запросов")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g *Gateway) clientIP(r *http.Request) string {
	if g.opts.TrustProxy {
		if ip := r.Header.Get("X-Real-IP"); ip != "" {
			return ip
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			return strings.TrimSpace(first)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (g *Gateway) cors(next http.Handler) http.Handler {
	allowed := func(origin string) bool {
		for _, o := range g.opts.AllowedOrigins {
			if o == "*" || o == origin {
				return true
			}
		}
		return false
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed(origin) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Expose-Headers", httpx.HeaderRequestID)
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
