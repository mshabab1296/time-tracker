package email

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

type SMTP struct {
	Address, From      string
	Username, Password string
	TLS                bool
}

const smtpTimeout = 15 * time.Second

func (sender SMTP) Send(to, subject, body string) error {
	host, port, err := net.SplitHostPort(sender.Address)
	if err != nil || host == "" || port == "" {
		return fmt.Errorf("SMTP_ADDRESS must be a host:port")
	}
	return sender.send(to, subject, body, host, port == "465", &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
}

func (sender SMTP) send(to, subject, body, host string, implicitTLS bool, tlsConfig *tls.Config) error {
	if (sender.Username == "") != (sender.Password == "") {
		return fmt.Errorf("SMTP authentication requires both username and password")
	}
	if (sender.Username != "" || implicitTLS) && !sender.TLS {
		return fmt.Errorf("SMTP authentication and implicit TLS require SMTP_TLS=true")
	}
	if strings.ContainsAny(to+sender.From+subject, "\r\n") {
		return fmt.Errorf("SMTP message headers must not contain line breaks")
	}
	deadline := time.Now().Add(smtpTimeout)
	conn, err := net.DialTimeout("tcp", sender.Address, smtpTimeout)
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	if implicitTLS {
		conn = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("initialize SMTP connection: %w", err)
	}
	defer client.Close()
	if sender.TLS && !implicitTLS {
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("SMTP STARTTLS failed: %w", err)
		}
	}
	if sender.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", sender.Username, sender.Password, host)); err != nil {
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}
	if err := client.Mail(sender.From); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	message := fmt.Sprintf("To: %s\r\nFrom: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", to, sender.From, subject, body)
	if _, err := fmt.Fprint(w, message); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
