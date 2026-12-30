package pkg

import (
	"net/http"
	"time"
)

func (a *App) homeHandler(w http.ResponseWriter, r *http.Request) {
	a.renderPage(w, "home.html", a.pageDataFromRequest(r))
}

func (a *App) logoutHandler(w http.ResponseWriter, r *http.Request) {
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
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
