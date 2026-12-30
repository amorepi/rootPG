package pkg

import (
	"fmt"
	"log"
	"net/http"
)

// HandleRuntimeError gestisce un errore di runtime applicativo:
// 1. Registra sempre l'errore nel file giornaliero logs/error_YYYY-MM-DD.log
// 2. In produzione (IsProd == true): mostra runtime-error.html (status 500) e invia mail-stackerror.html
// 3. In locale (IsProd == false): mostra runtime-error.html (status 500) con la traccia nel browser e NON invia email
func (a *App) HandleRuntimeError(w http.ResponseWriter, r *http.Request, errObj any) {
	if errObj == nil {
		return
	}

	errMsg := fmt.Sprintf("%v", errObj)
	reportPulito := formatCleanStack(errMsg)

	LogAppError("RUNTIME-ERROR", fmt.Sprintf("URL: %s | %s", r.URL.Path, reportPulito))

	data := a.pageDataFromRequest(r)
	data.Titolo = "Errore Interno di Esecuzione"

	if a.Cfg.IsProd {
		log.Printf("[RUNTIME ERROR]\n%s", reportPulito)
		go a.sendStackErrorEmail(r, errMsg, reportPulito)
	} else {
		data.Errore = errMsg
		data.Data = reportPulito
	}

	if err := a.renderTemplate(w, http.StatusInternalServerError, "runtime-error.html", data); err != nil {
		log.Printf("Fallback testuale runtime-error: %v", err)
		http.Error(w, "500 - Internal Server Error", http.StatusInternalServerError)
	}
}
