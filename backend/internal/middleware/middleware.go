package middleware

import (
	"log"
	"net/http"
	"time"
)

// Logging wraps handlers to emit request logs.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("[Sentinel] %s %s took %s", r.Method, r.RequestURI, time.Since(start))
	})
}
