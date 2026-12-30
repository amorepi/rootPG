package pkg

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
)

//go:embed *.html
var embeddedTemplates embed.FS

const pkgDir = "pkg"

// renderTemplate assembla layout-top, bodyFile e layout-footer su un buffer sicuro.
// In locale (IsProd == false) legge da disco; in produzione (IsProd == true) usa i file incorporati nel binario.
func (a *App) renderTemplate(w http.ResponseWriter, statusCode int, bodyFile string, data PageData) error {
	var tmpl *template.Template
	var err error

	if a.Cfg.IsProd {
		tmpl, err = template.ParseFS(embeddedTemplates, "layout-top.html", bodyFile, "layout-footer.html")
	} else {
		files := []string{
			filepath.Join(pkgDir, "layout-top.html"),
			filepath.Join(pkgDir, bodyFile),
			filepath.Join(pkgDir, "layout-footer.html"),
		}
		tmpl, err = template.ParseFiles(files...)
	}

	if err != nil {
		return fmt.Errorf("errore parsing (%s): %w", bodyFile, err)
	}

	var buf bytes.Buffer
	for _, sezione := range []string{"layout-top", "layout-body", "layout-footer"} {
		if err := tmpl.ExecuteTemplate(&buf, sezione, data); err != nil {
			return fmt.Errorf("errore esecuzione sezione %s (%s): %w", sezione, bodyFile, err)
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(statusCode)
	_, _ = buf.WriteTo(w)
	return nil
}

// renderPage invia una pagina HTML con status 200 OK.
func (a *App) renderPage(w http.ResponseWriter, bodyFile string, data PageData) {
	if err := a.renderTemplate(w, http.StatusOK, bodyFile, data); err != nil {
		log.Println(err)
		a.renderError(w, http.StatusInternalServerError, data)
	}
}

// renderError invia la pagina di errore (es. "404.html", "500.html") dentro il layout standard.
func (a *App) renderError(w http.ResponseWriter, statusCode int, data PageData) {
	errorFile := fmt.Sprintf("%d.html", statusCode)

	if err := a.renderTemplate(w, statusCode, errorFile, data); err != nil {
		log.Printf("Fallback testuale errore %d: %v", statusCode, err)
		http.Error(w, fmt.Sprintf("%d - %s", statusCode, http.StatusText(statusCode)), statusCode)
	}
}
