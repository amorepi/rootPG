package pkg

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"path/filepath"
	"strings"
	"time"
)

type MailerPayload struct {
	To      string // Se vuoto, invia a DEVELOPER_EMAIL
	Subject string
	Html    string
}

// Compila un template HTML email usando embed.FS in produzione o disco in locale
func (a *App) renderEmailTemplate(tmplFile string, data any) (string, error) {
	var tmpl *template.Template
	var err error

	if a.Cfg.IsProd {
		tmpl, err = template.ParseFS(embeddedTemplates, tmplFile)
	} else {
		tmpl, err = template.ParseFiles(filepath.Join(pkgDir, tmplFile))
	}
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Spedisce un'email HTML via SMTP (supporta sia TLS nativo su 465 sia StartTLS su 587)
func (a *App) inviaEmail(payload MailerPayload) error {
	smtpHost := strings.TrimSpace(GetEnv("SMTP_HOST", ""))
	smtpHost = strings.TrimPrefix(smtpHost, "https://")
	smtpHost = strings.TrimPrefix(smtpHost, "http://")
	smtpHost = strings.TrimSuffix(smtpHost, "/")

	smtpPort := strings.TrimSpace(GetEnv("SMTP_PORT", "465"))
	smtpUser := strings.TrimSpace(GetEnv("SMTP_USER", ""))
	smtpPass := a.Cfg.SMTPPass
	if smtpPass == "" {
		smtpPass = GetEnv("SMTP_PASS", "")
	}

	destinatario := strings.TrimSpace(payload.To)
	if destinatario == "" {
		destinatario = strings.TrimSpace(GetEnv("DEVELOPER_EMAIL", ""))
	}

	if smtpHost == "" || smtpUser == "" || smtpPass == "" || destinatario == "" {
		log.Println("[MAILER ERRORE]: Parametri SMTP mancanti (SMTP_HOST, SMTP_USER, SMTP_PASS, DEVELOPER_EMAIL)")
		return fmt.Errorf("configurazione SMTP incompleta")
	}

	message := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=\"UTF-8\"\r\n\r\n%s",
		smtpUser, destinatario, payload.Subject, payload.Html,
	)

	auth := smtp.PlainAuth("", smtpUser, smtpPass, smtpHost)
	tlsConfig := &tls.Config{
		InsecureSkipVerify: !a.Cfg.IsProd, // Verifica certificato rigorosa in produzione, flessibile in locale
		ServerName:         smtpHost,
	}

	addr := smtpHost + ":" + smtpPort
	dialer := &net.Dialer{Timeout: 10 * time.Second}

	if smtpPort == "465" {
		conn, err := tls.DialWithDialer(dialer, "tcp4", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("fallita connessione TLS su porta 465: %w", err)
		}
		defer conn.Close()

		c, err := smtp.NewClient(conn, smtpHost)
		if err != nil {
			return err
		}
		defer c.Quit()

		if err = c.Auth(auth); err != nil {
			return fmt.Errorf("autenticazione SMTP fallita: %w", err)
		}
		if err = c.Mail(smtpUser); err != nil {
			return err
		}
		if err = c.Rcpt(destinatario); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err = w.Write([]byte(message)); err != nil {
			return err
		}
		return w.Close()
	}

	// Fallback porta 587 (StartTLS)
	rawConn, err := dialer.Dial("tcp4", addr)
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(rawConn, smtpHost)
	if err != nil {
		rawConn.Close()
		return err
	}
	defer c.Quit()

	if err = c.StartTLS(tlsConfig); err != nil {
		return err
	}
	if err = c.Auth(auth); err != nil {
		return err
	}
	if err = c.Mail(smtpUser); err != nil {
		return err
	}
	if err = c.Rcpt(destinatario); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write([]byte(message)); err != nil {
		return err
	}
	return w.Close()
}

// Invia la mail di verifica SMTP e mostra messaggio a schermo
func (a *App) sendTestEmailHandler(w http.ResponseWriter, r *http.Request) {
	data := a.pageDataFromRequest(r)

	htmlBody, err := a.renderEmailTemplate("mail-test.html", data)
	if err != nil {
		log.Printf("[MAILER ERRORE]: Template mail-test.html non valido: %v", err)
		data.Titolo = "Configurazione Fallita"
		data.Messaggio = "Impossibile caricare o compilare il template mail.html."
		a.renderPage(w, "mail-notifica.html", data)
		return
	}

	err = a.inviaEmail(MailerPayload{
		Subject: fmt.Sprintf("[%s] - Verifica Connettività Mailer Completata", a.Cfg.ProjectName),
		Html:    htmlBody,
	})

	if err != nil {
		log.Printf("[MAILER ERRORE]: Invio SMTP fallito: %v", err)
		data.Titolo = "Invio Email Fallito"
		data.Messaggio = "Impossibile completare l'invio SMTP: " + err.Error()
	} else {
		data.Titolo = "Email inviata con successo"
		data.Messaggio = "Il messaggio di test è stato consegnato. Controlla la casella email."
	}

	a.renderPage(w, "mail-notifica.html", data)
}

// Contiene i dettagli tecnici inviati in mail-stackerror.html
type StackErrorData struct {
	ProjectName  string
	Path         string
	ErrorMessage string
	StackTrace   string
}

// Compila mail-stackerror.html e invia l'allerta critica all'amministratore
func (a *App) sendStackErrorEmail(r *http.Request, errMsg string, stack string) {
	routePath := "N/D"
	if r != nil && r.URL != nil {
		routePath = r.Method + " " + r.URL.Path
	}

	errData := StackErrorData{
		ProjectName:  a.Cfg.ProjectName,
		Path:         routePath,
		ErrorMessage: errMsg,
		StackTrace:   stack,
	}

	htmlBody, err := a.renderEmailTemplate("mail-stackerror.html", errData)
	if err != nil {
		log.Printf("[MAILER ERRORE]: Impossibile compilare mail-stackerror.html: %v", err)
		return
	}

	if err := a.inviaEmail(MailerPayload{
		Subject: fmt.Sprintf("[%s] - %s", a.Cfg.ProjectName, errData.ErrorMessage),
		Html:    htmlBody,
	}); err != nil {
		log.Printf("[MAILER ERRORE]: Invio mail-stackerror fallito: %v", err)
	}
}
