package email

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestSMTPDelivery(t *testing.T) {
	// Reuse the standard library's local test certificate; never disable verification.
	fixture := httptest.NewTLSServer(nil)
	fixture.Close()
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	for _, tc := range []struct {
		name                        string
		secure, implicit, noUpgrade bool
		untrusted                   bool
	}{
		{name: "Mailpit"},
		{name: "STARTTLS with authentication", secure: true},
		{name: "implicit TLS with authentication", secure: true, implicit: true},
		{name: "server refuses STARTTLS", secure: true, noUpgrade: true},
		{name: "untrusted certificate", secure: true, untrusted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			result := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					result <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				result <- smtpTestExchange(conn, fixture.TLS, tc.secure, tc.implicit, tc.noUpgrade, tc.untrusted)
			}()
			sender := SMTP{Address: listener.Addr().String(), From: "sender@example.com", TLS: tc.secure}
			if tc.secure {
				sender.Username, sender.Password = "test-user", "test-password"
			}
			clientTLS := &tls.Config{ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12, RootCAs: roots}
			if tc.untrusted {
				clientTLS.RootCAs = x509.NewCertPool()
			}
			if tc.secure {
				err = sender.send("recipient@example.com", "Test subject", "Test body", "127.0.0.1", tc.implicit, clientTLS)
			} else {
				err = sender.Send("recipient@example.com", "Test subject", "Test body")
			}
			if (err != nil) != (tc.noUpgrade || tc.untrusted) {
				t.Errorf("unexpected send result: %v", err)
			}
			if serverErr := <-result; serverErr != nil {
				t.Fatal(serverErr)
			}
		})
	}
}

func smtpTestExchange(conn net.Conn, tlsConfig *tls.Config, secure, implicit, noUpgrade, untrusted bool) error {
	if implicit {
		conn = tls.Server(conn, tlsConfig)
	}
	reader := bufio.NewReader(conn)
	respond := func(response string) error {
		_, err := fmt.Fprintf(conn, "%s\r\n", response)
		return err
	}
	expect := func(prefix, response string) error {
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		if !strings.HasPrefix(line, prefix) {
			return fmt.Errorf("expected %q, got %q", prefix, line)
		}
		return respond(response)
	}
	if err := respond("220 test SMTP"); err != nil {
		return err
	}
	if secure && !implicit {
		if err := expect("EHLO ", "250-test\r\n250 STARTTLS"); err != nil {
			return err
		}
		if noUpgrade {
			if err := expect("STARTTLS", "454 TLS unavailable"); err != nil {
				return err
			}
			// A failed upgrade must close the connection instead of authenticating.
			if _, err := reader.ReadString('\n'); err != io.EOF {
				return fmt.Errorf("expected connection close after failed STARTTLS, got %v", err)
			}
			return nil
		}
		if err := expect("STARTTLS", "220 ready for TLS"); err != nil {
			return err
		}
		secureConn := tls.Server(conn, tlsConfig)
		if err := secureConn.Handshake(); err != nil {
			if untrusted {
				return nil
			}
			return err
		}
		if untrusted {
			return fmt.Errorf("client accepted an untrusted certificate")
		}
		conn = secureConn
		reader = bufio.NewReader(conn)
	}
	if secure {
		if err := expect("EHLO ", "250-test\r\n250 AUTH PLAIN"); err != nil {
			return err
		}
		if err := expect("AUTH PLAIN "+base64.StdEncoding.EncodeToString([]byte("\x00test-user\x00test-password")), "235 authenticated"); err != nil {
			return err
		}
	} else if err := expect("EHLO ", "250 test"); err != nil {
		return err
	}
	for _, step := range [][2]string{{"MAIL FROM:<sender@example.com>", "250 ok"}, {"RCPT TO:<recipient@example.com>", "250 ok"}, {"DATA", "354 send message"}} {
		if err := expect(step[0], step[1]); err != nil {
			return err
		}
	}
	message, err := textproto.NewReader(reader).ReadDotBytes()
	if err != nil {
		return err
	}
	if !strings.Contains(string(message), "Subject: Test subject\n") || !strings.Contains(string(message), "\n\nTest body\n") {
		return fmt.Errorf("unexpected message: %s", message)
	}
	if err := respond("250 accepted"); err != nil {
		return err
	}
	return expect("QUIT", "221 bye")
}

func TestSMTPRejectsInvalidConfiguration(t *testing.T) {
	for _, sender := range []SMTP{
		{Address: "localhost:1025", Username: "test-user"},
		{Address: "localhost:1025", Username: "test-user", Password: "test-password"},
		{Address: "localhost:465"},
		{Address: "localhost"},
	} {
		if err := sender.Send("recipient@example.com", "Test", "Hello"); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}
