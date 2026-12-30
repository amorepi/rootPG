package dashboard

import (
	"bytes"
	"database/sql"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed *.html
var dashboardFS embed.FS

// OverviewPayload unifica i dati dei 3 sotto-pannelli
type OverviewPayload struct {
	Metrics   []MetricCard
	Tools     []ToolButton
	Databases []ToolButton
}

// HealthStatusPayload contiene i dati della pagina Health Check
type HealthStatusPayload struct {
	Status   string
	DBStatus string
}

// LogsPayload contiene l'elenco dei file di log e il contenuto del file selezionato
type LogsPayload struct {
	Files        []string
	SelectedFile string
	Content      string
}

// PageContext permette a dashboard di popolare i campi dinamici di pkg.PageData senza import circolari
type PageContext interface {
	SetTitle(t string)
	SetError(e string)
	SetPayload(p any)
	GetProjectName() string
}

// Module gestisce tutte le viste e gli endpoint della dashboard amministrativa
type Module struct {
	DB         *sql.DB
	IsProd     bool
	LayoutFS   fs.FS
	PageDataFn func(r *http.Request) any
}

// NewModule inizializza il modulo dashboard collegandolo al layout principale di pkg
func NewModule(db *sql.DB, isProd bool, layoutFS fs.FS, pageDataFn func(r *http.Request) any) *Module {
	return &Module{
		DB:         db,
		IsProd:     isProd,
		LayoutFS:   layoutFS,
		PageDataFn: pageDataFn,
	}
}

// OverviewHandler compila i 3 sotto-pannelli della Dashboard con dati reali
func (m *Module) OverviewHandler(w http.ResponseWriter, r *http.Request) {
	ctx := m.PageDataFn(r).(PageContext)
	ctx.SetTitle("Dashboard Amministratore")
	ctx.SetPayload(OverviewPayload{
		Metrics:   CollectMetrics(m.DB),
		Tools:     GetToolButtons(),
		Databases: GetDatabaseButtons(),
	})
	m.render(w, "dashboard-main", ctx)
}

// StructureHandler mostra l'albero dei file del progetto
func (m *Module) StructureHandler(w http.ResponseWriter, r *http.Request) {
	ctx := m.PageDataFn(r).(PageContext)
	ctx.SetTitle("Struttura Progetto")
	ctx.SetPayload(BuildProjectTree(ctx.GetProjectName()))
	m.render(w, "tool-structure-view", ctx)
}

// MarkdownHandler renderizza un file .md dalla root del progetto
func (m *Module) MarkdownHandler(targetFile, title string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := m.PageDataFn(r).(PageContext)
		ctx.SetTitle(title)
		htmlContent, err := ReadAndFormatMarkdown(targetFile)
		if err != nil {
			ctx.SetError("File non trovato: " + targetFile)
		}
		ctx.SetPayload(htmlContent)
		m.render(w, "tool-markdown-view", ctx)
	}
}

// HealthViewHandler mostra la pagina Health Check con layout completo
func (m *Module) HealthViewHandler(w http.ResponseWriter, r *http.Request) {
	ctx := m.PageDataFn(r).(PageContext)
	ctx.SetTitle("Health Check Sistema")

	dbState := "Connesso e operativo"
	if m.DB == nil {
		dbState = "Non configurato"
	} else if err := m.DB.PingContext(r.Context()); err != nil {
		dbState = "Errore: " + err.Error()
	}

	ctx.SetPayload(HealthStatusPayload{
		Status:   "OK (200)",
		DBStatus: dbState,
	})
	m.render(w, "tool-health-view", ctx)
}

// LogsHandler mostra l'elenco dei file logs/error_YYYY-MM-DD.log e il contenuto di quello selezionato
func (m *Module) LogsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := m.PageDataFn(r).(PageContext)
	ctx.SetTitle("Log Errori Applicativi")

	const logsDir = "logs"
	var logFiles []string

	if entries, err := os.ReadDir(logsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "error_") && strings.HasSuffix(e.Name(), ".log") {
				logFiles = append(logFiles, e.Name())
			}
		}
	}

	// Ordina dal più recente al più vecchio
	sort.Sort(sort.Reverse(sort.StringSlice(logFiles)))

	selected := filepath.Base(r.URL.Query().Get("file"))
	if selected == "." || selected == "/" || !strings.HasPrefix(selected, "error_") || !strings.HasSuffix(selected, ".log") {
		selected = ""
	}
	if selected == "" && len(logFiles) > 0 {
		selected = logFiles[0]
	}

	var content string
	if selected != "" {
		raw, err := os.ReadFile(filepath.Join(logsDir, selected))
		if err != nil {
			ctx.SetError("Impossibile leggere il file di log: " + selected)
		} else {
			content = string(raw)
		}
	}

	ctx.SetPayload(LogsPayload{
		Files:        logFiles,
		SelectedFile: selected,
		Content:      content,
	})
	m.render(w, "tool-logs-view", ctx)
}

// DownloadLogHandler scarica il singolo file selezionato oppure tutti i log uniti in un unico file
func (m *Module) DownloadLogHandler(w http.ResponseWriter, r *http.Request) {
	const logsDir = "logs"

	if r.URL.Query().Get("mode") == "all" {
		entries, err := os.ReadDir(logsDir)
		if err != nil {
			http.Error(w, "Cartella logs non trovata", http.StatusNotFound)
			return
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "error_") && strings.HasSuffix(e.Name(), ".log") {
				names = append(names, e.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(names)))

		var combined strings.Builder
		for _, name := range names {
			raw, err := os.ReadFile(filepath.Join(logsDir, name))
			if err == nil {
				combined.WriteString("=== " + name + " ===\n")
				combined.Write(raw)
				combined.WriteString("\n\n")
			}
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="all_error_logs.log"`)
		_, _ = w.Write([]byte(combined.String()))
		return
	}

	target := filepath.Base(r.URL.Query().Get("file"))
	if !strings.HasPrefix(target, "error_") || !strings.HasSuffix(target, ".log") {
		http.Error(w, "File non valido", http.StatusBadRequest)
		return
	}

	fullPath := filepath.Join(logsDir, target)
	if _, err := os.Stat(fullPath); err != nil {
		http.Error(w, "File non trovato", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, target))
	http.ServeFile(w, r, fullPath)
}

// DeleteLogHandler elimina un singolo file di log o tutti i file error_*.log tramite POST
func (m *Module) DeleteLogHandler(w http.ResponseWriter, r *http.Request) {
	const logsDir = "logs"
	mode := r.FormValue("mode")

	if mode == "all" {
		if entries, err := os.ReadDir(logsDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasPrefix(e.Name(), "error_") && strings.HasSuffix(e.Name(), ".log") {
					_ = os.Remove(filepath.Join(logsDir, e.Name()))
				}
			}
		}
		http.Redirect(w, r, "/dashboard/logs", http.StatusSeeOther)
		return
	}

	target := filepath.Base(r.FormValue("file"))
	if strings.HasPrefix(target, "error_") && strings.HasSuffix(target, ".log") {
		_ = os.Remove(filepath.Join(logsDir, target))
	}

	http.Redirect(w, r, "/dashboard/logs", http.StatusSeeOther)
}

// UsersHandler mostra la tabella utenti di PostgreSQL
func (m *Module) UsersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := m.PageDataFn(r).(PageContext)
	ctx.SetTitle("Anagrafica Utenti")
	utenti, err := FetchAllUsers(m.DB)
	if err != nil {
		ctx.SetError("Impossibile leggere la tabella users: " + err.Error())
	}
	ctx.SetPayload(utenti)
	m.render(w, "database-users-view", ctx)
}

// render assembla layout-top, la vista specifica della dashboard e layout-footer
func (m *Module) render(w http.ResponseWriter, bodyTemplateName string, pageData any) {
	var tmpl *template.Template
	var err error

	if m.IsProd {
		tmpl, err = template.ParseFS(m.LayoutFS, "layout-top.html", "layout-footer.html")
		if err == nil {
			tmpl, err = tmpl.ParseFS(dashboardFS, "*.html")
		}
	} else {
		tmpl, err = template.ParseFiles("pkg/layout-top.html", "pkg/layout-footer.html")
		if err == nil {
			tmpl, err = tmpl.ParseGlob("pkg/dashboard/*.html")
		}
	}

	if err != nil {
		log.Printf("[DASHBOARD RENDER ERRORE]: %v", err)
		http.Error(w, "Errore caricamento template dashboard: "+err.Error(), http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	for _, sezione := range []string{"layout-top", bodyTemplateName, "layout-footer"} {
		if err := tmpl.ExecuteTemplate(&buf, sezione, pageData); err != nil {
			log.Printf("[DASHBOARD EXEC ERRORE] (%s): %v", sezione, err)
			http.Error(w, "Errore compilazione template dashboard", http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}
