// ----------------------------------------------------------------------------
// Stabilità Operativa, Graceful Shutdown e Endpoint /health.
// Cosa otteniamo:
// 1. Endpoint GET /health (pkg/health.go): restituisce una risposta JSON leggera e standard con
// 		lo stato del server, la versione, il nome del progetto e l'esito del ping in tempo reale
// 		su PostgreSQL (200 OK se tutto è operativo, 503 Service Unavailable se il DB non risponde).
// 		Utile sia per verifiche rapide sia per script di monitoraggio su VPS.
// 2. Graceful Shutdown + Timeout di sicurezza (main.go):
// 	• Imposta timeout espliciti su http.Server (ReadTimeout, WriteTimeout, IdleTimeout) per evitare che
// 		connessioni lente o appese blocchino risorse sulla VPS.
// 	• Intercetta i segnali di arresto del sistema operativo (SIGINT quando premi Ctrl+C sul Mac, SIGTERM
// 		quando lanci systemctl restart o systemctl stop sulla VPS) e attende fino a 10 secondi che le
// 		richieste HTTP in corso vengano completate prima di chiudere il pool di PostgreSQL e terminare il processo
// ----------------------------------------------------------------------------

package pkg

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type HealthResponse struct {
	Status    string `json:"status"`
	Project   string `json:"project"`
	Version   string `json:"version"`
	Database  string `json:"database"`
	Timestamp string `json:"timestamp"`
}

// Risponde con lo stato di salute dell'applicazione e del database (GET /health)
func (a *App) healthHandler(w http.ResponseWriter, r *http.Request) {
	dbStatus := "ok"
	httpStatus := http.StatusOK

	if a.DB == nil {
		dbStatus = "non_configurato"
		httpStatus = http.StatusServiceUnavailable
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := a.DB.PingContext(ctx); err != nil {
			dbStatus = "errore_connessione"
			httpStatus = http.StatusServiceUnavailable
		}
	}

	if httpStatus != http.StatusOK {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(httpStatus)
		_ = json.NewEncoder(w).Encode(HealthResponse{
			Status:    "degraded",
			Project:   a.Cfg.ProjectName,
			Version:   a.Cfg.Version,
			Database:  dbStatus,
			Timestamp: time.Now().Format(time.RFC3339),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(HealthResponse{
		Status:    "ok",
		Project:   a.Cfg.ProjectName,
		Version:   a.Cfg.Version,
		Database:  dbStatus,
		Timestamp: time.Now().Format(time.RFC3339),
	})
}
