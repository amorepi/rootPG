package pkg

import (
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// formatCleanStack estrae solo file, riga e funzione senza codici esadecimali
func formatCleanStack(errMsg string) string {
	const maxDepth = 32
	var pcs [maxDepth]uintptr
	n := runtime.Callers(3, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])

	timestamp := time.Now().Format("2006-01-02 15:04:05")
	// Prima riga pulita con il solo messaggio dell'errore runtime
	righe := []string{errMsg}

	for {
		frame, more := frames.Next()

		// Filtra solo i file del nostro progetto (esclude runtime.* e net/http)
		if strings.Contains(frame.Function, "rootPG") && !strings.Contains(frame.Function, "formatCleanStack") {
			fileName := filepath.Base(frame.File)
			funcName := filepath.Base(frame.Function)
			riga := fmt.Sprintf("%s  |  %-20s : linea %-4d  |  %s", timestamp, fileName, frame.Line, funcName)
			righe = append(righe, riga)
		}

		if !more {
			break
		}
	}

	return strings.Join(righe, "\n")
}

// withGlobalMiddlewares avvolge il router con scudo anti-panic, security headers e verifica sessione.
func (a *App) withGlobalMiddlewares(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Scudo Anti-Panic (Recovery)
		defer func() {
			if rec := recover(); rec != nil {
				errMsg := fmt.Sprintf("%v", rec)
				reportPulito := formatCleanStack(errMsg)

				LogAppError("PANIC-500", fmt.Sprintf("URL: %s | %s", r.URL.Path, reportPulito))

				data := a.pageDataFromRequest(r)

				if !a.Cfg.IsProd {
					// REGOLA 1: In locale niente traccia in console; passiamo il report al box di 500.html
					data.Data = reportPulito
				} else {
					// In produzione logghiamo su journald
					log.Printf("[PANIC RECOVERED]\n%s", reportPulito)
				}

				// REGOLA 2: Invia l'email con il report pulito (manteniamo attivo anche in locale per i test)
				go a.sendStackErrorEmail(r, errMsg, reportPulito)

				a.renderError(w, http.StatusInternalServerError, data)
			}
		}()

		// 2. Security Headers HTTP
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

		// 2b. Protezione CSRF (verifica che richieste mutative provengano dallo stesso Host)
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete || r.Method == http.MethodPatch {
			origin := r.Header.Get("Origin")
			if origin != "" {
				originHost := strings.TrimPrefix(origin, "https://")
				originHost = strings.TrimPrefix(originHost, "http://")
				if originHost != r.Host {
					log.Printf("[SECURITY CSRF] Richiesta %s bloccata: Origin '%s' != Host '%s'", r.Method, originHost, r.Host)
					a.renderError(w, http.StatusForbidden, a.pageDataFromRequest(r))
					return
				}
			}
		}

		// 3. Controllo revoca istantanea su PostgreSQL
		if payload, err := a.getSessionPayload(r); err == nil && a.DB != nil {
			var attivoDB bool
			errDB := a.DB.QueryRow(`SELECT attivo FROM users WHERE id = $1`, payload.UserID).Scan(&attivoDB)
			if errDB != nil || !attivoDB {
				log.Printf("[SECURITY] Sessione revocata per user_id=%d (utente disabilitato o rimosso).", payload.UserID)
				http.SetCookie(w, &http.Cookie{
					Name:     CookieSessionName,
					Value:    "",
					Path:     "/",
					Expires:  time.Unix(0, 0),
					MaxAge:   -1,
					HttpOnly: true,
					Secure:   a.Cfg.IsProd,
					SameSite: http.SameSiteLaxMode,
				})
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}
