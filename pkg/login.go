package pkg

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func (a *App) showLoginHandler(w http.ResponseWriter, r *http.Request) {
	data := a.pageDataFromRequest(r)
	data.Titolo = "Accedi"

	if r.URL.Query().Get("registrato") == "successo" {
		data.Messaggio = "Registrazione completata! Ora puoi accedere."
	}

	if !a.Cfg.IsProd {
		data.Data = map[string]string{
			"DefaultEmail": "piero@ingamore.it",
			"DefaultPass":  "0",
		}
	}

	a.renderPage(w, "login.html", data)
}

func (a *App) loginPostHandler(w http.ResponseWriter, r *http.Request) {
	data := a.newPageData(nil)
	data.Titolo = "Accedi"

	ip := clientIP(r)
	if blocked, wait := a.Limiter.isBlocked(ip); blocked {
		data.Errore = fmt.Sprintf("Troppi tentativi falliti. Riprova tra %d secondi.", int(wait.Seconds())+1)
		a.renderPage(w, "login.html", data)
		return
	}

	emailcell := strings.TrimSpace(r.FormValue("emailcell"))
	password := r.FormValue("password")

	if emailcell == "" || password == "" {
		data.Errore = "Inserisci email o cellulare e password."
		a.renderPage(w, "login.html", data)
		return
	}

	var userID int64
	var passwordHash, email, cellulare, ruolo, pathphoto string
	var attivo bool

	query := `SELECT id, password_hash, email, cellulare, ruolo, attivo, pathphoto FROM users WHERE LOWER(email) = LOWER($1) OR REPLACE(cellulare, '+39', '') = REPLACE($1, '+39', '')`
	err := a.DB.QueryRow(query, emailcell).Scan(&userID, &passwordHash, &email, &cellulare, &ruolo, &attivo, &pathphoto)

	if errors.Is(err, sql.ErrNoRows) {
		log.Printf("[LOGIN FLOW] Account non trovato per '%s'. Dirottamento su Signup.", emailcell)
		http.Redirect(w, r, "/signup", http.StatusSeeOther)
		return
	} else if err != nil {
		LogAppError("LOGIN-DB", fmt.Sprintf("Errore query login (%s): %v", emailcell, err))
		log.Printf("[ERRORE DB] Login fallito: %v", err)
		a.renderError(w, http.StatusInternalServerError, data)
		return
	}

	if !attivo {
		data.Errore = "Questo account è disabilitato."
		a.renderPage(w, "login.html", data)
		return
	}

	errBcrypt := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password))
	if errBcrypt != nil {
		if passwordHash == password || (password == "amorepi" && passwordHash == "amorepi") {
			if err := a.setSessionCookie(w, userID, email, cellulare, ruolo, attivo, pathphoto); err != nil {
				LogAppError("LOGIN-CRYPTO", fmt.Sprintf("Errore cookie cambio password (%s): %v", email, err))
				a.renderError(w, http.StatusInternalServerError, data)
				return
			}
			a.Limiter.reset(ip)
			log.Printf("[LOGIN SECURITY] Password iniziale rilevata per %s. Reindirizzamento a /setpassword.", email)
			http.Redirect(w, r, "/setpassword?reason=force", http.StatusSeeOther)
			return
		}
		a.Limiter.recordFailure(ip)
		data.Errore = "Credenziali non valide."
		a.renderPage(w, "login.html", data)
		return
	}

	if err := a.setSessionCookie(w, userID, email, cellulare, ruolo, attivo, pathphoto); err != nil {
		LogAppError("LOGIN-CRYPTO", fmt.Sprintf("Impossibile generare la sessione (%s): %v", email, err))
		log.Printf("[ERRORE CRYPTO] Impossibile generare la sessione: %v", err)
		a.renderError(w, http.StatusInternalServerError, data)
		return
	}
	a.Limiter.reset(ip)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
