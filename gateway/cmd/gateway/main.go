package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wrote {
		r.status = code
		r.wrote = true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wrote {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.NewResponseController reach Flush etc. on the real writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)

		log.Printf("method=%s path=%s status=%d duration=%s remote=%s",
			r.Method, r.URL.Path, rec.status,
			time.Since(start).Round(time.Microsecond), r.RemoteAddr)
	})
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	listenAddr := envOrDefault("LISTEN_ADDR", ":8080")
	rawUpstream := envOrDefault("UPSTREAM_URL", "http://localhost:8081")

	upstreamURL, err := url.ParseRequestURI(rawUpstream)
	if err != nil || upstreamURL.Host == "" ||
		(upstreamURL.Scheme != "http" && upstreamURL.Scheme != "https") {
		log.Fatalf("invalid UPSTREAM_URL %q: %v", rawUpstream, err)
	}

	// The gateway is the edge: client-sent X-Forwarded-* headers are untrusted.
	// Rewrite strips them before our func runs; SetXForwarded adds the real peer IP.
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(upstreamURL)
			pr.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("upstream_error method=%s path=%s upstream=%s err=%v",
				r.Method, r.URL.Path, upstreamURL.Redacted(), err)
			http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		},
	}

	server := &http.Server{
		Addr:              listenAddr,
		Handler:           loggingMiddleware(proxy),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("gateway listening on %s -> %s", listenAddr, upstreamURL.Redacted())
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server failed: %v", err)
	}
}
