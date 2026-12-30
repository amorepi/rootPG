package pkg

import (
	"cmp"
	"database/sql"
	"fmt"
	"net/http"
	"os"

	"rootPG/pkg/dashboard"
)

// PageData unifica i dati statici di configurazione e quelli dinamici della singola pagina/richiesta
type PageData struct {
	// Campi statici/immutabili (valorizzati una sola volta all'avvio)
	ProjectName string
	Version     string
	LogoUrl     string
	AvatarUrl   string
	TypeRoot    string
	VersRoot    string
	Domain      string
	Prod        bool
	// Campi dinamici (valorizzati per ogni singola richiesta utente)
	User      *TokenPayload // Se != nil -> utente autenticato; se nil -> anonimo
	UserRole  string
	Titolo    string
	Errore    string
	Messaggio string
	Data      any
}

func (p *PageData) SetTitle(t string)      { p.Titolo = t }
func (p *PageData) SetError(e string)      { p.Errore = e }
func (p *PageData) SetPayload(d any)       { p.Data = d }
func (p *PageData) GetProjectName() string { return p.ProjectName }

// App contiene le dipendenze condivise e lo stampo immutabile dei dati pagina
type App struct {
	Cfg             Config
	DB              *sql.DB
	DefaultPageData PageData
	Limiter         *RateLimiter
}

// Restituisce una copia pulita dei dati statici e imposta quelli dinamici della richiesta
func (a *App) newPageData(user *TokenPayload) PageData {
	data := a.DefaultPageData
	data.User = user
	if user != nil {
		if user.PathPhoto != "" {
			data.AvatarUrl = user.PathPhoto
		}
		if user.Ruolo == "admin" {
			data.UserRole = "Amministratore"
		} else {
			data.UserRole = user.Ruolo
		}
	}
	return data
}

// SetupRoutes viene eseguita UNA SOLA VOLTA all'avvio del server
func SetupRoutes(cfg Config, db *sql.DB) http.Handler {
	app := &App{
		Cfg: cfg,
		DB:  db,
		DefaultPageData: PageData{
			ProjectName: cfg.ProjectName,
			Version:     cfg.Version,
			LogoUrl:     cfg.LogoUrl,
			AvatarUrl:   cfg.AvatarUrl,
			TypeRoot:    cmp.Or(cfg.TypeRoot, "rootPG"),
			VersRoot:    cmp.Or(cfg.VersRoot, "v1.0.0"),
			Domain:      cfg.Domain,
			Prod:        cfg.IsProd,
		},
	}

	app.Limiter = newRateLimiter(cfg.IsProd)

	mux := http.NewServeMux()
	fs := http.FileServer(http.Dir("./html"))

	// --- Elenco rotte applicative (una riga ciascuna) ---
	mux.HandleFunc("GET /{$}", app.homeHandler)
	mux.HandleFunc("GET /login", app.showLoginHandler)
	mux.HandleFunc("POST /login", app.loginPostHandler)
	mux.HandleFunc("GET /logout", app.logoutHandler)
	mux.HandleFunc("GET /signup", app.showSignupHandler)
	mux.HandleFunc("POST /signup", app.signupPostHandler)
	mux.HandleFunc("GET /mail-test", app.requireRole("admin", app.sendTestEmailHandler))
	mux.HandleFunc("GET /health", app.healthHandler)

	// -------------------------------------------------------------------------------------------------
	// Rotta temporanea di test per mostrare lo stato di test-panic
	mux.HandleFunc("GET /test-panic", app.requireRole("admin", func(w http.ResponseWriter, r *http.Request) {
		numero := 100
		zero := 0
		risultato := numero / zero // Genera runtime error: integer divide by zero
		_, _ = fmt.Fprintln(w, risultato)
	}))
	// Rotta temporanea di test per mostrare lo stato di runtime-error
	mux.HandleFunc("GET /test-runtime-error", app.requireRole("admin", func(w http.ResponseWriter, r *http.Request) {
		err := fmt.Errorf("errore di runtime simulato nel progetto %s", app.Cfg.ProjectName)
		app.HandleRuntimeError(w, r, err)
	}))
	// -------------------------------------------------------------------------------------------------

	// Rotte protette (richiedono login attivo)
	mux.HandleFunc("GET /setpassword", app.requireRole("", app.showSetPasswordHandler))
	mux.HandleFunc("POST /setpassword", app.requireRole("", app.setPasswordPostHandler))
	mux.HandleFunc("GET /profile", app.requireRole("", app.showProfileHandler))
	mux.HandleFunc("POST /profile", app.requireRole("", app.updateProfileHandler))
	mux.HandleFunc("POST /profile/avatar/delete", app.requireRole("", app.deleteAvatarHandler))

	// Inizializzazione modulo Dashboard (divide et impera)
	dash := dashboard.NewModule(db, cfg.IsProd, embeddedTemplates, func(r *http.Request) any {
		pd := app.pageDataFromRequest(r)
		return &pd
	})

	// Rotte riservate esclusivamente al ruolo "admin"
	mux.HandleFunc("GET /dashboard", app.requireRole("admin", dash.OverviewHandler))
	mux.HandleFunc("GET /dashboard/structure", app.requireRole("admin", dash.StructureHandler))
	mux.HandleFunc("GET /dashboard/view-changelog", app.requireRole("admin", dash.MarkdownHandler("CHANGELOG.md", "Registro Modifiche")))
	mux.HandleFunc("GET /dashboard/health", app.requireRole("admin", dash.HealthViewHandler))
	mux.HandleFunc("GET /dashboard/logs", app.requireRole("admin", dash.LogsHandler))
	mux.HandleFunc("GET /dashboard/logs/download", app.requireRole("admin", dash.DownloadLogHandler))
	mux.HandleFunc("POST /dashboard/logs/delete", app.requireRole("admin", dash.DeleteLogHandler))
	mux.HandleFunc("GET /dashboard/users", app.requireRole("admin", dash.UsersHandler))

	// --- Catch-all per file statici in ./html e 404 ---
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")

		if _, err := os.Stat("./html" + r.URL.Path); os.IsNotExist(err) {
			app.renderError(w, http.StatusNotFound, app.pageDataFromRequest(r))
			return
		}

		fs.ServeHTTP(w, r)
	})

	return app.withGlobalMiddlewares(mux)
}
