// --------------------------------------------------------------------------------------------------------
// Blocca un indirizzo IP per 5 minuti dopo 5 tentativi falliti consecutivi in produzione (IsProd == true),
// mentre in locale (IsProd == false) lascia una soglia alta (50 tentativi) per non intralciarti
// mai nei test
// --------------------------------------------------------------------------------------------------------
package pkg

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type attemptInfo struct {
	count     int
	blockedAt time.Time
}

type RateLimiter struct {
	mu       sync.Mutex
	attempts map[string]*attemptInfo
	maxTries int
	blockFor time.Duration
}

func newRateLimiter(isProd bool) *RateLimiter {
	maxTries := 50 // Permissivo sul Mac in sviluppo
	if isProd {
		maxTries = 5 // Rigoroso sulla VPS in produzione
	}
	return &RateLimiter{
		attempts: make(map[string]*attemptInfo),
		maxTries: maxTries,
		blockFor: 5 * time.Minute,
	}
}

// clientIP estrae l'IP reale del visitatore anche dietro proxy Nginx
func clientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// isBlocked restituisce true se l'IP è bloccato e il tempo residuo d'attesa
func (rl *RateLimiter) isBlocked(ip string) (bool, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	info, exists := rl.attempts[ip]
	if !exists || info.blockedAt.IsZero() {
		return false, 0
	}

	elapsed := time.Since(info.blockedAt)
	if elapsed >= rl.blockFor {
		delete(rl.attempts, ip)
		return false, 0
	}

	return true, rl.blockFor - elapsed
}

// recordFailure incrementa i tentativi falliti e attiva il blocco al raggiungimento del limite
func (rl *RateLimiter) recordFailure(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	info, exists := rl.attempts[ip]
	if !exists {
		info = &attemptInfo{}
		rl.attempts[ip] = info
	}

	info.count++
	if info.count >= rl.maxTries {
		info.blockedAt = time.Now()
	}
}

// reset azzera il contatore quando l'autenticazione riesce
func (rl *RateLimiter) reset(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.attempts, ip)
}
