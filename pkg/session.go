package pkg

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

const CookieSessionName = "session_token"

// TokenPayload contiene i dati dell'utente cifrati nel cookie di sessione
type TokenPayload struct {
	UserID    int64     `json:"user_id"`
	Email     string    `json:"email"`
	Cellulare string    `json:"cellulare"`
	Ruolo     string    `json:"ruolo"`
	Attivo    bool      `json:"attivo"`
	PathPhoto string    `json:"pathphoto"`
	Scadenza  time.Time `json:"scadenza"`
}

func ottieniChiaveAES() []byte {
	chiave := os.Getenv("SEGRETO_AES")
	if len(chiave) != 32 {
		return []byte("chiave-segreta-da-32-caratteri!!")
	}
	return []byte(chiave)
}

func (a *App) setSessionCookie(w http.ResponseWriter, userID int64, email, cellulare, ruolo string, attivo bool, pathphoto string) error {
	durata := 30 * 24 * time.Hour
	if a.Cfg.IsProd {
		durata = 24 * time.Hour
	}

	payload := TokenPayload{
		UserID:    userID,
		Email:     email,
		Cellulare: cellulare,
		Ruolo:     ruolo,
		Attivo:    attivo,
		PathPhoto: pathphoto,
		Scadenza:  time.Now().Add(durata),
	}

	plaintext, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	block, err := aes.NewCipher(ottieniChiaveAES())
	if err != nil {
		return err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonce := make([]byte, aesGCM.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}

	ciphertext := aesGCM.Seal(nonce, nonce, plaintext, nil)
	token := base64.URLEncoding.EncodeToString(ciphertext)

	http.SetCookie(w, &http.Cookie{
		Name:     CookieSessionName,
		Value:    token,
		Path:     "/",
		Expires:  time.Now().Add(durata),
		MaxAge:   int(durata.Seconds()),
		HttpOnly: true,
		Secure:   a.Cfg.IsProd,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// getSessionPayload legge e decifra il cookie dell'utente corrente
func (a *App) getSessionPayload(r *http.Request) (*TokenPayload, error) {
	cookie, err := r.Cookie(CookieSessionName)
	if err != nil {
		return nil, err
	}

	ciphertext, err := base64.URLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return nil, errors.New("decodifica base64 fallita")
	}

	block, err := aes.NewCipher(ottieniChiaveAES())
	if err != nil {
		return nil, err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := aesGCM.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("token troppo corto")
	}

	plaintext, err := aesGCM.Open(nil, ciphertext[:nonceSize], ciphertext[nonceSize:], nil)
	if err != nil {
		return nil, errors.New("firma token non valida")
	}

	var payload TokenPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return nil, err
	}

	if time.Now().After(payload.Scadenza) {
		return nil, errors.New("sessione scaduta")
	}

	return &payload, nil
}

// Popola PageData leggendo automaticamente la sessione dal cookie
func (a *App) pageDataFromRequest(r *http.Request) PageData {
	if payload, err := a.getSessionPayload(r); err == nil && payload.Attivo {
		return a.newPageData(payload)
	}
	return a.newPageData(nil)
}

// Protegge una rotta verificando login attivo e ruolo autorizzato
func (a *App) requireRole(ruoloRichiesto string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		payload, err := a.getSessionPayload(r)
		if err != nil || !payload.Attivo {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if ruoloRichiesto != "" && payload.Ruolo != ruoloRichiesto {
			a.renderError(w, http.StatusForbidden, a.pageDataFromRequest(r))
			return
		}
		next(w, r)
	}
}
