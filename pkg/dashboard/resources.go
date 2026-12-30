package dashboard

import (
	"bytes"
	"database/sql"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type MetricCard struct {
	Title       string
	Value       template.HTML
	BadgeText   string
	BadgeClass  string
	IsFullWidth bool
	IsHalfWidth bool
}

func getOSDetails() (nomeOS, versioneOS string) {
	if runtime.GOOS == "darwin" {
		nameOut, _ := exec.Command("sw_vers", "-productName").Output()
		verOut, _ := exec.Command("sw_vers", "-productVersion").Output()
		nomeOS = strings.TrimSpace(string(nameOut))
		if nomeOS == "" {
			nomeOS = "macOS"
		}
		ver := strings.TrimSpace(string(verOut))
		if ver == "" {
			ver = "N/D"
		}
		versioneOS = fmt.Sprintf("%s (%s)", ver, runtime.GOARCH)
		return nomeOS, versioneOS
	}

	// Linux (/etc/os-release)
	data, err := os.ReadFile("/etc/os-release")
	if err == nil {
		var name, version string
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "NAME=") {
				name = strings.Trim(strings.TrimPrefix(line, "NAME="), "\"")
			} else if strings.HasPrefix(line, "VERSION=") {
				version = strings.Trim(strings.TrimPrefix(line, "VERSION="), "\"")
			}
		}
		if name != "" {
			if version == "" {
				version = runtime.GOARCH
			} else {
				version = fmt.Sprintf("%s (%s)", version, runtime.GOARCH)
			}
			return name, version
		}
	}

	return runtime.GOOS, runtime.GOARCH
}

func getNginxInfo() (valore, badge, badgeClass string) {
	cmd := exec.Command("nginx", "-v")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "Non installato (Ambiente locale)", "Locale", "text-bg-secondary"
	}
	// nginx -v scrive su stderr: "nginx version: nginx/1.24.0 (Ubuntu)"
	raw := strings.TrimSpace(stderr.String())
	raw = strings.TrimPrefix(raw, "nginx version: ")
	if raw == "" {
		raw = "Installato"
	}
	return raw, "Attivo", "text-bg-success"
}

func leggiRamLinux() float64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0.0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if kb, err := strconv.ParseFloat(fields[1], 64); err == nil {
					return kb / 1024 / 1024
				}
			}
		}
	}
	return 0.0
}

func leggiRamMac() float64 {
	cmd := exec.Command("sysctl", "-n", "hw.memsize")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return 0.0
	}
	if bytesVal, err := strconv.ParseFloat(strings.TrimSpace(out.String()), 64); err == nil {
		return bytesVal / 1024 / 1024 / 1024
	}
	return 0.0
}

func getSpazioDisco() string {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return "Errore lettura disco"
	}
	all := stat.Blocks * uint64(stat.Bsize)
	free := stat.Bfree * uint64(stat.Bsize)

	allGb := float64(all) / 1024 / 1024 / 1024
	freeGb := float64(free) / 1024 / 1024 / 1024

	return fmt.Sprintf("%.1f GB liberi su %.1f GB totali", freeGb, allGb)
}

func CollectMetrics(db *sql.DB) []MetricCard {
	nomeOS, versioneOS := getOSDetails()
	nginxVal, nginxBadge, nginxBadgeClass := getNginxInfo()
	versioneGo := fmt.Sprintf("%s / Native Server", runtime.Version())
	spazioDisco := getSpazioDisco()

	var ramTotale float64
	if runtime.GOOS == "darwin" {
		ramTotale = leggiRamMac()
	} else {
		ramTotale = leggiRamLinux()
	}

	ramValore := "Rilevazione hardware fallita"
	ramBadge := "N/D"
	ramBadgeClass := "text-bg-warning"
	if ramTotale > 0 {
		ramValore = fmt.Sprintf("%.1f GB totali rilevati", ramTotale)
		ramBadge = "Ottimale"
		ramBadgeClass = "text-bg-success"
	}

	dbValore := "Non configurato"
	dbBadge := "Assente"
	dbBadgeClass := "text-bg-warning"
	if db != nil {
		if err := db.Ping(); err == nil {
			var pgVer string
			if err := db.QueryRow("SHOW server_version").Scan(&pgVer); err == nil {
				dbValore = fmt.Sprintf("PostgreSQL %s (Connesso)", pgVer)
			} else {
				dbValore = "PostgreSQL (Connesso)"
			}
			dbBadge = "Operativo"
			dbBadgeClass = "text-bg-success"
		} else {
			dbValore = "PostgreSQL (Non raggiungibile)"
			dbBadge = "Errore"
			dbBadgeClass = "text-bg-danger"
		}
	}

	return []MetricCard{
		{Title: "Sistema Operativo", Value: template.HTML(nomeOS), IsHalfWidth: true},
		{Title: "Versione OS / Architettura", Value: template.HTML(versioneOS), IsHalfWidth: true},
		{Title: "Motore Backend Attivo", Value: template.HTML(versioneGo), IsHalfWidth: true},
		{Title: "Server Web Nginx", Value: template.HTML(nginxVal), BadgeText: nginxBadge, BadgeClass: nginxBadgeClass, IsHalfWidth: true},
		{Title: "Memoria RAM Fisica", Value: template.HTML(ramValore), BadgeText: ramBadge, BadgeClass: ramBadgeClass, IsHalfWidth: true},
		{Title: "Archiviazione Disco (Root)", Value: template.HTML(spazioDisco), IsHalfWidth: true},
		{Title: "Motore Database", Value: template.HTML(dbValore), BadgeText: dbBadge, BadgeClass: dbBadgeClass, IsFullWidth: true},
	}
}
