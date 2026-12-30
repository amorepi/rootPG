package pkg

import (
	"log"
	"net/http"

	"golang.org/x/crypto/bcrypt"
)

func (a *App) showSetPasswordHandler(w http.ResponseWriter, r *http.Request) {
	data := a.pageDataFromRequest(r)
	data.Titolo = "Modifica Password"
	if r.URL.Query().Get("reason") == "force" {
		data.Messaggio = "Per sicurezza, imposta subito una nuova password personale (minimo 8 caratteri)."
	}
	a.renderPage(w, "setpassword.html", data)
}

func (a *App) setPasswordPostHandler(w http.ResponseWriter, r *http.Request) {
	payload, err := a.getSessionPayload(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	data := a.pageDataFromRequest(r)
	data.Titolo = "Modifica Password"

	password1 := r.FormValue("password1")
	password2 := r.FormValue("password2")

	if a.Cfg.IsProd && len(password1) < 8 {
		data.Errore = "La nuova password deve contenere almeno 8 caratteri"
		a.renderPage(w, "setpassword.html", data)
		return
	}

	if password1 != password2 {
		data.Errore = "Le password inserite non corrispondono."
		a.renderPage(w, "setpassword.html", data)
		return
	}

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password1), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("[ERRORE CRYPTO] Cifratura password fallita: %v", err)
		a.renderError(w, http.StatusInternalServerError, data)
		return
	}

	_, err = a.DB.Exec(`UPDATE users SET password_hash = $1 WHERE id = $2`, string(hashedBytes), payload.UserID)
	if err != nil {
		log.Printf("[ERRORE DB] Aggiornamento password fallito: %v", err)
		a.renderError(w, http.StatusInternalServerError, data)
		return
	}

	// Dopo il cambio password, disconnettiamo per far riaccedere con la nuova password
	http.Redirect(w, r, "/logout", http.StatusSeeOther)
}
