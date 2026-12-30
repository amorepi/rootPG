// ----------------------------------------------------------------------------
// (Nota: verifica che cfg.TypeRoot in main.go venga valorizzato o usi pkg.GetEnv("TYPE_ROOT", "rootPG"),
// così nella riga [START] non stampa [Template: ] vuoto come si vedeva prima nei log).
// ----------------------------------------------------------------------------
// In Produzione quando lanci systemctl restart rootPG-bin.service o systemctl stop rootPG-bin.service:
//  1. systemd invia automaticamente SIGTERM: Non uccide il processo di colpo (SIGKILL), ma invia il
//     segnale gentile SIGTERM — lo stesso identico segnale intercettato dal tuo signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM
//  2. Nessuna richiesta troncata durante i deploy: Se un utente sta caricando una pagina o inviando un form
//     proprio nell'istante in cui aggiorni il binario sulla VPS, srv.Shutdown(ctx) completa quella richiesta
//     prima di spegnere il server (entro i 10 secondi di tolleranza, ben al di sotto dei 90 secondi di timeout predefiniti di systemd
//  3. Connessioni PostgreSQL chiuse in modo pulito: Chiamando db.Close() prima dell'uscita, PostgreSQL rilascia subito gli slot di
//     connessione invece di lasciarli appesi fino al timeout di rete.
//  4. Traccia chiara nei log: Le righe [SHUTDOWN] Segnale ricevuto... e [SHUTDOWN] Server arrestato correttamente. finiscono
//     ordinatamente dentro journalctl -u rootPG-bin.service, confermandoti che ogni ∏riavvio è avvenuto senza errori.
//
// ----------------------------------------------------------------------------
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"rootPG/pkg"

	_ "github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	cfg := pkg.LoadConfig()

	// ==============================================================================================
	// Rileviamo la versione del template da cui deriva il progetto
	pattern := filepath.Join(".", "root??v*")
	files, err := filepath.Glob(pattern)
	if err != nil {
		log.Fatalf("Pattern non valido: %v", err)
	}
	if len(files) == 0 {
		fmt.Println("Nessun file trovato.")
		return
	}
	base := filepath.Base(files[0])
	if len(base) > 6 {
		cfg.VersRoot = base[6:] // Restituisce la versione attuale del template (v1.0.0)
	}

	// ==============================================================================================
	var db *sql.DB
	if cfg.DatabaseURL == "" {
		log.Println("AVVISO: DATABASE_URL non impostata (in attesa del Modulo 06).")
	} else {
		db, err = sql.Open("postgres", cfg.DatabaseURL)
		if err != nil {
			log.Fatalf("Impossibile inizializzare il driver PostgreSQL: %v", err)
		}
		db.SetMaxOpenConns(25)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(5 * time.Minute)

		if err = db.Ping(); err != nil {
			log.Printf("ATTENZIONE: PostgreSQL non risponde ancora: %v", err)
		}
	}

	// ==============================================================================================
	handler := pkg.SetupRoutes(cfg, db)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Avvio del server in una goroutine separata
	go func() {
		fmt.Printf("[START] %s (%s) [Template: %s] operativo sulla porta %s...\n", cfg.ProjectName, cfg.Version, cfg.TypeRoot, cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Errore critico avvio server HTTP: %v", err)
		}
	}()

	// Attesa segnali di arresto (Ctrl+C in locale o systemctl stop/restart sulla VPS)
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)
	<-stopChan

	fmt.Println("\n[SHUTDOWN] Segnale ricevuto, chiusura pulita in corso...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("[SHUTDOWN ERRORE] Chiusura forzata server HTTP: %v", err)
	}

	if db != nil {
		if err := db.Close(); err != nil {
			log.Printf("[SHUTDOWN ERRORE] Chiusura database: %v", err)
		}
	}

	fmt.Println("[SHUTDOWN] Server arrestato correttamente.")
}
