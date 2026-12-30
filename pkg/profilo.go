package pkg

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxAvatarSize = 2 << 20 // Limite 2 MB
	avatarDiskDir = "./html/img"
)

// UserProfile mappa i campi della tabella users necessari al form
type UserProfile struct {
	ID        int64
	Cognome   string
	Nome      string
	Email     string
	Cellulare string
	Ruolo     string
	Attivo    bool
	PathPhoto string
	CreatoIl  time.Time
}

// =================================================================================================================
func (a *App) getUserProfileByID(userID int64) (UserProfile, error) {
	// =================================================================================================================
	var u UserProfile
	query := `SELECT id, cognome, nome, email, cellulare, ruolo, attivo, pathphoto, creato_il FROM users WHERE id = $1`
	err := a.DB.QueryRow(query, userID).Scan(
		&u.ID, &u.Cognome, &u.Nome, &u.Email, &u.Cellulare, &u.Ruolo, &u.Attivo, &u.PathPhoto, &u.CreatoIl,
	)
	return u, err
}

// =================================================================================================================
func rimuoviAvatarUtente(userID int64, fileDaMantenere string) {
	// =================================================================================================================
	pattern := filepath.Join(avatarDiskDir, fmt.Sprintf("u_%06d_*", userID))
	vecchiFile, err := filepath.Glob(pattern)
	if err != nil {
		LogAppError("AVATAR-GLOB", fmt.Sprintf("Errore ricerca vecchi avatar user_id=%d: %v", userID, err))
		return
	}
	for _, f := range vecchiFile {
		if filepath.Base(f) != fileDaMantenere {
			if err := os.Remove(f); err != nil {
				LogAppError("AVATAR-DELETE", fmt.Sprintf("Impossibile rimuovere %s: %v", f, err))
			}
		}
	}
}

// =================================================================================================================
func (a *App) showProfileHandler(w http.ResponseWriter, r *http.Request) {
	// =================================================================================================================
	// GET /profile: estrae i dati dal DB e presenta il form
	data := a.pageDataFromRequest(r)
	data.SetTitle("Profilo Utente")

	u, err := a.getUserProfileByID(data.User.UserID)
	if err != nil {
		LogAppError("PROFILE-GET", fmt.Sprintf("Errore lettura profilo user_id=%d: %v", data.User.UserID, err))
		a.HandleRuntimeError(w, r, err)
		return
	}

	data.SetPayload(u)
	a.renderPage(w, "profilo.html", data)
}

// =================================================================================================================
func (a *App) updateProfileHandler(w http.ResponseWriter, r *http.Request) {
	// =================================================================================================================
	// POST /profile: aggiorna dati anagrafici ed eventuale nuova foto in un'unica operazione
	data := a.pageDataFromRequest(r)
	data.SetTitle("Profilo Utente")

	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarSize)
	if err := r.ParseMultipartForm(maxAvatarSize); err != nil {
		u, _ := a.getUserProfileByID(data.User.UserID)
		data.SetPayload(u)
		data.SetError("File troppo grande: dimensione massima consentita 2 MB.")
		a.renderPage(w, "profilo.html", data)
		return
	}

	cognome := strings.TrimSpace(r.FormValue("cognome"))
	nome := strings.TrimSpace(r.FormValue("nome"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	cellulare := strings.TrimSpace(r.FormValue("cellulare"))

	oldProfile, err := a.getUserProfileByID(data.User.UserID)
	if err != nil {
		LogAppError("PROFILE-UPDATE", fmt.Sprintf("Errore recupero profilo user_id=%d: %v", data.User.UserID, err))
		a.HandleRuntimeError(w, r, err)
		return
	}

	u := UserProfile{
		ID:        data.User.UserID,
		Cognome:   cognome,
		Nome:      nome,
		Email:     email,
		Cellulare: cellulare,
		Ruolo:     oldProfile.Ruolo,
		Attivo:    oldProfile.Attivo,
		PathPhoto: oldProfile.PathPhoto,
		CreatoIl:  oldProfile.CreatoIl,
	}
	data.SetPayload(u)

	// 1. Convalida dati anagrafici
	if cognome == "" || nome == "" || email == "" {
		data.SetError("Cognome, Nome ed Email sono obbligatori.")
		a.renderPage(w, "profilo.html", data)
		return
	}
	if !strings.Contains(email, "@") || !strings.Contains(email, ".") {
		data.SetError("Inserisci un indirizzo email valido.")
		a.renderPage(w, "profilo.html", data)
		return
	}
	if cellulare != "" && !rxCellulare.MatchString(cellulare) {
		data.SetError("Formato numero cellulare non valido (es. 3381112233 o +393381112233).")
		a.renderPage(w, "profilo.html", data)
		return
	}

	// 2. Controlla se l'utente ha anche selezionato una nuova foto
	newPhotoName := oldProfile.PathPhoto
	var newDiskPath string

	file, _, errFile := r.FormFile("avatar")
	if errFile == nil {
		defer file.Close()

		header := make([]byte, 512)
		if _, err := file.Read(header); err != nil {
			LogAppError("AVATAR-READ", err.Error())
			a.HandleRuntimeError(w, r, err)
			return
		}

		var ext string
		switch http.DetectContentType(header) {
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		default:
			data.SetError("Formato immagine non supportato. Usa JPG, PNG o WebP.")
			a.renderPage(w, "profilo.html", data)
			return
		}

		if _, err := file.Seek(0, io.SeekStart); err != nil {
			LogAppError("AVATAR-SEEK", err.Error())
			a.HandleRuntimeError(w, r, err)
			return
		}

		newPhotoName = fmt.Sprintf("u_%06d_%d%s", data.User.UserID, time.Now().Unix(), ext)
		newDiskPath = filepath.Join(avatarDiskDir, newPhotoName)

		dst, err := os.Create(newDiskPath)
		if err != nil {
			LogAppError("AVATAR-CREATE", fmt.Sprintf("Errore creazione %s: %v", newDiskPath, err))
			a.HandleRuntimeError(w, r, err)
			return
		}
		defer dst.Close()

		if _, err := io.Copy(dst, file); err != nil {
			_ = os.Remove(newDiskPath)
			LogAppError("AVATAR-COPY", fmt.Sprintf("Errore scrittura %s: %v", newDiskPath, err))
			a.HandleRuntimeError(w, r, err)
			return
		}
	} else if errFile != http.ErrMissingFile {
		LogAppError("AVATAR-FORM", errFile.Error())
		data.SetError("Errore nella lettura del file immagine.")
		a.renderPage(w, "profilo.html", data)
		return
	}

	// 3. Aggiorna tutto insieme su PostgreSQL
	query := `UPDATE users SET cognome = $1, nome = $2, email = $3, cellulare = $4, pathphoto = $5 WHERE id = $6`
	if _, err := a.DB.Exec(query, cognome, nome, email, cellulare, newPhotoName, data.User.UserID); err != nil {
		if newDiskPath != "" {
			_ = os.Remove(newDiskPath)
		}
		errMsg := strings.ToLower(err.Error())
		if strings.Contains(errMsg, "unique") || strings.Contains(errMsg, "duplicate") {
			data.SetError("Email o numero di cellulare già associati a un altro account.")
			a.renderPage(w, "profilo.html", data)
			return
		}
		LogAppError("PROFILE-DB-UPDATE", err.Error())
		a.HandleRuntimeError(w, r, err)
		return
	}

	// 4. Se è stata caricata una nuova foto, elimina TUTTI i precedenti file u_xxxxxx_* dell'utente
	if newDiskPath != "" {
		rimuoviAvatarUtente(data.User.UserID, newPhotoName)
	}

	// 5. Aggiorna cookie di sessione e reindirizza alla Homepage
	if err := a.setSessionCookie(w, data.User.UserID, email, cellulare, oldProfile.Ruolo, oldProfile.Attivo, newPhotoName); err != nil {
		LogAppError("PROFILE-SESSION", err.Error())
		a.HandleRuntimeError(w, r, err)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// =================================================================================================================
func (a *App) deleteAvatarHandler(w http.ResponseWriter, r *http.Request) {
	// =================================================================================================================
	// POST /profile/avatar/delete: elimina tutte le foto utente u_xxxxxx_* e ripristina User.png
	data := a.pageDataFromRequest(r)

	if _, err := a.DB.Exec(`UPDATE users SET pathphoto = '' WHERE id = $1`, data.User.UserID); err != nil {
		LogAppError("AVATAR-DB-DELETE", err.Error())
		a.HandleRuntimeError(w, r, err)
		return
	}

	rimuoviAvatarUtente(data.User.UserID, "")

	if err := a.setSessionCookie(w, data.User.UserID, data.User.Email, data.User.Cellulare, data.User.Ruolo, data.User.Attivo, ""); err != nil {
		LogAppError("AVATAR-SESSION-DELETE", err.Error())
		a.HandleRuntimeError(w, r, err)
		return
	}

	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}
