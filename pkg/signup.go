package pkg

import (
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var rxCellulare = regexp.MustCompile(`^\+?[0-9]{9,15}$`)

func (a *App) showSignupHandler(w http.ResponseWriter, r *http.Request) {
	data := a.pageDataFromRequest(r)
	data.Titolo = "Registrazione"
	data.Messaggio = r.URL.Query().Get("msg")

	if !a.Cfg.IsProd {
		data.Data = map[string]string{
			"Nome":      "Peter",
			"Cognome":   "Love",
			"Email":     "amorepietro1@gmail.com",
			"Cellulare": "3381112233",
		}
	}

	a.renderPage(w, "signup.html", data)
}

func (a *App) signupPostHandler(w http.ResponseWriter, r *http.Request) {
	data := a.newPageData(nil)
	data.Titolo = "Registrazione"

	ip := clientIP(r)
	if blocked, wait := a.Limiter.isBlocked(ip); blocked {
		data.Errore = fmt.Sprintf("Troppi tentativi falliti. Riprova tra %d secondi.", int(wait.Seconds())+1)
		a.renderPage(w, "signup.html", data)
		return
	}

	if a.DB == nil {
		data.Errore = "Database non connesso."
		a.renderPage(w, "signup.html", data)
		return
	}

	cognome := strings.TrimSpace(r.FormValue("cognome"))
	nome := strings.TrimSpace(r.FormValue("nome"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	cellulare := strings.TrimSpace(r.FormValue("cellulare"))
	password := r.FormValue("password")

	data.Data = map[string]string{
		"Nome":      nome,
		"Cognome":   cognome,
		"Email":     email,
		"Cellulare": cellulare,
	}

	if cognome == "" || nome == "" || email == "" || cellulare == "" || password == "" {
		data.Errore = "Tutti i campi sono obbligatori."
		a.renderPage(w, "signup.html", data)
		return
	}

	minLen := 8
	if !a.Cfg.IsProd {
		minLen = 1
	}
	if len(password) < minLen {
		data.Errore = fmt.Sprintf("La password deve contenere almeno %d caratteri.", minLen)
		a.renderPage(w, "signup.html", data)
		return
	}

	if !rxCellulare.MatchString(cellulare) {
		data.Errore = "Formato numero cellulare non valido (es. 3381112233 o +393381112233)."
		a.renderPage(w, "signup.html", data)
		return
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("[SIGNUP ERRORE] Hashing fallito: %v", err)
		a.renderError(w, http.StatusInternalServerError, data)
		return
	}

	query := `
		INSERT INTO users (cognome, nome, email, cellulare, password_hash, ruolo, attivo) 
		VALUES ($1, $2, $3, $4, $5, 'user', true)`

	_, err = a.DB.Exec(query, cognome, nome, email, cellulare, string(hashBytes))
	if err != nil {
		log.Printf("[SIGNUP ERRORE] Inserimento a database fallito: %v", err)
		a.Limiter.recordFailure(ip)
		errMsg := strings.ToLower(err.Error())
		if strings.Contains(errMsg, "unique") || strings.Contains(errMsg, "duplicate") {
			data.Errore = "Email o numero di cellulare già registrati nel sistema."
			a.renderPage(w, "signup.html", data)
			return
		}
		a.renderError(w, http.StatusInternalServerError, data)
		return
	}

	a.Limiter.reset(ip)
	http.Redirect(w, r, "/login?registrato=successo", http.StatusSeeOther)
}
