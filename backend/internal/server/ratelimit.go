package server

import (
	"net/http"
	"sync"
	"time"

	"acsst/internal/platform/httpx"
)

// loginLimiter limita los intentos por IP en los endpoints públicos de autenticación
// (20 solicitudes cada 5 minutos) para mitigar ataques de fuerza bruta.
func loginLimiter(next http.Handler) http.Handler {
	type bucket struct {
		count int
		reset time.Time
	}
	var mu sync.Mutex
	buckets := map[string]*bucket{}
	const limit, window = 20, 5 * time.Minute
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := httpx.ClientIP(r)
		now := time.Now()
		mu.Lock()
		if len(buckets) > 10000 {
			for k, b := range buckets {
				if now.After(b.reset) {
					delete(buckets, k)
				}
			}
		}
		b, ok := buckets[ip]
		if !ok || now.After(b.reset) {
			b = &bucket{reset: now.Add(window)}
			buckets[ip] = b
		}
		b.count++
		exceeded := b.count > limit
		mu.Unlock()
		if exceeded {
			httpx.WriteError(w, r, httpx.NewError(http.StatusTooManyRequests, "demasiadas_solicitudes", "Demasiados intentos. Espere unos minutos."))
			return
		}
		next.ServeHTTP(w, r)
	})
}
