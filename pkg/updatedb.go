package pkg

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const triggerFileDB = "UpdateDB.txt"

type MigrazioneDB struct {
	Versione    int
	Descrizione string
	SQL         string
}

// Registro cronologico delle modifiche al DB (aggiungere sempre in coda con numero progressivo)
var storicoMigrazioni = []MigrazioneDB{
	{
		Versione:    1,
		Descrizione: "Ricostruzione tabella users con ordine colonne aggiornato (pathphoto) e indice cellulare",
		SQL: `
			-- 1. Crea la nuova tabella con l'ordine esatto desiderato e tutti i vincoli
			CREATE TABLE users_new (
				id SERIAL PRIMARY KEY,
				cognome VARCHAR(100) NOT NULL DEFAULT '',
				nome VARCHAR(100) NOT NULL DEFAULT '',
				email VARCHAR(255) UNIQUE NOT NULL DEFAULT '',
				cellulare VARCHAR(30) NOT NULL DEFAULT '',
				password_hash TEXT NOT NULL DEFAULT '',
				ruolo VARCHAR(50) NOT NULL DEFAULT 'user',
				attivo BOOLEAN NOT NULL DEFAULT true,
				pathphoto VARCHAR(255) NOT NULL DEFAULT '',
				creato_il TIMESTAMPTZ NOT NULL DEFAULT NOW()
			);

			-- 2. Copia i dati dalla vecchia tabella (bonificando eventuali NULL)
			INSERT INTO users_new (id, cognome, nome, email, cellulare, password_hash, ruolo, attivo, pathphoto, creato_il)
			SELECT
				id,
				COALESCE(cognome, ''),
				COALESCE(nome, ''),
				COALESCE(email, ''),
				COALESCE(cellulare, ''),
				COALESCE(password_hash, ''),
				COALESCE(ruolo, 'user'),
				COALESCE(attivo, true),
				COALESCE(pathphoto, ''),
				COALESCE(creato_il, NOW())
			FROM users;

			-- 3. Riallinea il contatore SERIAL (id) al valore massimo esistente
			SELECT setval(
				pg_get_serial_sequence('users_new', 'id'),
				COALESCE((SELECT MAX(id) FROM users_new), 1),
				(SELECT COUNT(*) > 0 FROM users_new)
			);

			-- 4. Elimina la vecchia tabella e rinomina la nuova (insieme a PK e indici)
			DROP TABLE users;
			ALTER TABLE users_new RENAME TO users;
			ALTER INDEX users_new_pkey RENAME TO users_pkey;
			ALTER INDEX users_new_email_key RENAME TO users_email_key;

			-- 5. Ricrea l'indice univoco parziale sul cellulare
			CREATE UNIQUE INDEX idx_users_cellulare_unique
			ON users (cellulare)
			WHERE cellulare <> '';
		`,
	},
}

// CheckAndRunLocalMigrations controlla la presenza di UpdateDB.txt ed esegue l'aggiornamento protetto
func CheckAndRunLocalMigrations(db *sql.DB, dbURL string) error {
	// 1. Se il file trigger non esiste, esce subito senza fare nulla
	if _, err := os.Stat(triggerFileDB); os.IsNotExist(err) {
		return nil
	}

	log.Println("[UPDATEDB] Rilevato file UpdateDB.txt: avvio procedura di aggiornamento database...")

	// 2. Backup preventivo automatico tramite pg_dump prima di toccare i dati
	if err := creaBackupLocaleDB(dbURL); err != nil {
		return fmt.Errorf("backup preventivo fallito (aggiornamento annullato): %w", err)
	}

	// 3. Creazione tabella di tracciamento storico se assente
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			versione INT PRIMARY KEY,
			descrizione TEXT NOT NULL DEFAULT '',
			applicata_il TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`)
	if err != nil {
		return fmt.Errorf("impossibile creare schema_migrations: %w", err)
	}

	// 4. Legge l'ultima versione già applicata
	var ultimaVersione int
	_ = db.QueryRow(`SELECT COALESCE(MAX(versione), 0) FROM schema_migrations`).Scan(&ultimaVersione)
	log.Printf("[UPDATEDB] Versione attuale del database: %d", ultimaVersione)

	// 5. Esegue in ordine cronologico solo le migrazioni successive
	eseguite := 0
	for _, m := range storicoMigrazioni {
		if m.Versione <= ultimaVersione {
			continue
		}

		log.Printf("[UPDATEDB] Applicazione Migrazione #%d: %s...", m.Versione, m.Descrizione)

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("errore avvio transazione #%d: %w", m.Versione, err)
		}

		if _, err := tx.Exec(m.SQL); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("errore SQL nella migrazione #%d (%s): %w", m.Versione, m.Descrizione, err)
		}

		if _, err := tx.Exec(`INSERT INTO schema_migrations (versione, descrizione) VALUES ($1, $2)`, m.Versione, m.Descrizione); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("errore registrazione migrazione #%d: %w", m.Versione, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("errore commit migrazione #%d: %w", m.Versione, err)
		}

		log.Printf("[UPDATEDB] Migrazione #%d completata con successo.", m.Versione)
		eseguite++
	}

	if eseguite == 0 {
		log.Println("[UPDATEDB] Nessuna nuova migrazione da applicare: database già aggiornato.")
	}

	// 6. Disinnesco automatico: rimuove UpdateDB.txt solo se tutto è andato a buon fine
	if err := os.Remove(triggerFileDB); err != nil {
		return fmt.Errorf("migrazioni riuscite ma impossibile rimuovere %s: %w", triggerFileDB, err)
	}

	log.Println("[UPDATEDB] File UpdateDB.txt rimosso. Sistema disinnescato.")
	return nil
}

func creaBackupLocaleDB(dbURL string) error {
	backupDir := "_db_backups"
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return err
	}

	dbName := "backup"
	if parts := strings.Split(dbURL, "/"); len(parts) > 0 {
		last := parts[len(parts)-1]
		dbName = strings.Split(last, "?")[0]
	}

	timestamp := time.Now().Format("20060102_150405")
	filePath := filepath.Join(backupDir, fmt.Sprintf("%s_pre_update_%s.sql", dbName, timestamp))

	cmd := exec.Command("pg_dump", "--dbname="+dbURL, "-f", filePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, string(output))
	}

	log.Printf("[UPDATEDB] Backup preventivo salvato in: %s", filePath)
	return nil
}
