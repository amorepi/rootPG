package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	errorLogsDir     = "logs"
	maxErrorLogFiles = 30 // Mantiene al massimo gli ultimi 30 giorni con errori
)

var errorLogMu sync.Mutex

// LogAppError registra un errore applicativo nel file giornaliero logs/error_YYYY-MM-DD.log.
// Non crea alcun file finché non si verifica effettivamente un errore.
func LogAppError(contesto, dettaglio string) {
	errorLogMu.Lock()
	defer errorLogMu.Unlock()

	if err := os.MkdirAll(errorLogsDir, 0755); err != nil {
		return
	}

	now := time.Now()
	fileName := fmt.Sprintf("error_%s.log", now.Format("2006-01-02"))
	fullPath := filepath.Join(errorLogsDir, fileName)

	// Verifica se il file del giorno è nuovo per avviare la pulizia dei più vecchi
	_, statErr := os.Stat(fullPath)
	isNewFile := os.IsNotExist(statErr)

	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0640)
	if err != nil {
		return
	}
	defer f.Close()

	riga := fmt.Sprintf("[%s] [%s] %s\n", now.Format("15:04:05"), strings.ToUpper(contesto), dettaglio)
	_, _ = f.WriteString(riga)

	if isNewFile {
		pulisciVecchiErrorLog()
	}
}

// pulisciVecchiErrorLog mantiene solo gli ultimi maxErrorLogFiles file error_YYYY-MM-DD.log
func pulisciVecchiErrorLog() {
	entries, err := os.ReadDir(errorLogsDir)
	if err != nil {
		return
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "error_") && strings.HasSuffix(e.Name(), ".log") {
			files = append(files, e.Name())
		}
	}

	if len(files) <= maxErrorLogFiles {
		return
	}

	// L'ordinamento alfabetico coincide con quello cronologico (YYYY-MM-DD)
	sort.Strings(files)
	daRimuovere := len(files) - maxErrorLogFiles
	for i := 0; i < daRimuovere; i++ {
		_ = os.Remove(filepath.Join(errorLogsDir, files[i]))
	}
}
