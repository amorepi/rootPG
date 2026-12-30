package pkg

import (
	"bufio"
	"log"
	"os"
	"strings"
)

// Config raccoglie tutte le impostazioni dell'applicazione caricate all'avvio
type Config struct {
	IsProd      bool // true se esiste /var/www (VPS), false in locale (Mac)
	Port        string
	ProjectName string
	Version     string
	TypeRoot    string
	VersRoot    string
	LogoUrl     string
	AvatarUrl   string
	DatabaseURL string
	SegretoAES  string
	SMTPPass    string
	Domain      string
}

// Verifica la presenza della cartella /var/www sul server
func isProductionEnvironment() bool {
	info, err := os.Stat("/var/www")
	return err == nil && info.IsDir()
}

// loadDotEnv legge un file .env senza librerie esterne.
// Se il file non esiste, prosegue silenziosamente usando i default o le env di sistema.
func loadDotEnv(filename string) {
	file, err := os.Open(filename)
	if err != nil {
		return // Nessun file .env presente: nessun errore, si usano env di sistema/default
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Ignora righe vuote e commenti
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Divide solo al primo '=' (utile per URL o password che contengono '=')
		key, val, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		// Rimuove eventuali apici singoli o doppi attorno al valore
		val = strings.Trim(val, `"'`)

		// Non sovrascrive variabili già impostate nell'ambiente del sistema operativo
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}

	// Controllo obbligatorio di eventuali errori di lettura durante la scansione
	if err := scanner.Err(); err != nil {
		log.Printf("Errore durante la lettura del file %s: %v", filename, err)
	}
}

// GetEnv legge una variabile d'ambiente o restituisce il valore di fallback se assente
func GetEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

// LoadConfig inizializza la struct Config leggendo prima .env e poi l'ambiente
func LoadConfig() Config {
	loadDotEnv(".env")

	return Config{
		IsProd:      isProductionEnvironment(),
		Port:        GetEnv("PORT", "8080"),
		ProjectName: GetEnv("PROJECT_NAME", "rootPG"),
		Version:     GetEnv("APP_VERSION", "v1.0.0"),
		LogoUrl:     GetEnv("LOGO_URL", "MiniServiziLogo50.png"),
		AvatarUrl:   GetEnv("AVATAR_URL", "User.png"),
		DatabaseURL: GetEnv("DATABASE_URL", ""),
		SegretoAES:  GetEnv("SEGRETO_AES", ""),
		SMTPPass:    GetEnv("SMTP_PASS", ""),
		Domain:      GetEnv("DOMAIN", "localhost"),
	}
}
