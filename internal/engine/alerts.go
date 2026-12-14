package engine

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/soimthe1/netwatch/internal/store"
)

var allKinds = []string{"down", "cpu", "supply", "forecast", "printer", "sensor"}

// Evaluate returns the problems currently true for d and the alert kinds it
// evaluated (other kinds keep their state, e.g. while a device is down).
func Evaluate(d *store.Device, cfg Config) ([]store.Alert, []string) {
	mk := func(kind, key, sev, msg string) store.Alert {
		return store.Alert{DeviceID: d.ID, Kind: kind, Key: key, Severity: sev, Message: msg}
	}
	if d.Status == "down" {
		return []store.Alert{mk("down", "", "critical", "Device is not responding to ping or SNMP")}, []string{"down"}
	}
	var out []store.Alert
	if d.CPU >= float64(cfg.CPUWarnPct) {
		out = append(out, mk("cpu", "", "warning", fmt.Sprintf("CPU at %.0f%%", d.CPU)))
	}
	if p := d.Details.Printer; p != nil {
		for _, s := range p.Supplies {
			switch {
			case s.State == "empty":
				out = append(out, mk("supply", s.Name, "critical", s.Name+" is empty"))
			case s.State == "low":
				out = append(out, mk("supply", s.Name, "warning", fmt.Sprintf("%s low (%.0f%%)", s.Name, s.Pct)))
			case s.DaysLeft >= 0 && s.DaysLeft <= float64(cfg.ForecastWarnDays):
				out = append(out, mk("forecast", s.Name, "info", fmt.Sprintf("%s expected to run out in about %.0f days", s.Name, s.DaysLeft)))
			}
		}
		for _, e := range p.Errors {
			if e == "low toner" || e == "no toner" { // covered by supply alerts
				continue
			}
			sev := "critical"
			if strings.HasPrefix(e, "low") || strings.Contains(e, "near") || strings.Contains(e, "overdue") {
				sev = "warning"
			}
			out = append(out, mk("printer", e, sev, "Printer reports: "+e))
		}
	}
	for _, s := range d.Details.Sensors {
		switch s.State {
		case "warning":
			out = append(out, mk("sensor", s.Kind+":"+s.Name, "warning", fmt.Sprintf("%s %s is %s %s", s.Kind, s.Name, s.State, s.Value)))
		case "critical", "shutdown", "notFunctioning":
			out = append(out, mk("sensor", s.Kind+":"+s.Name, "critical", fmt.Sprintf("%s %s is %s %s", s.Kind, s.Name, s.State, s.Value)))
		}
	}
	return out, allKinds
}

// syncAlerts opens new problems and closes resolved ones, notifying on both.
func (e *Engine) syncAlerts(d *store.Device, cfg Config) error {
	active, kinds := Evaluate(d, cfg)
	open, err := e.st.OpenAlerts(d.ID)
	if err != nil {
		return err
	}
	byKey := map[string]store.Alert{}
	for _, a := range open {
		byKey[a.Kind+"|"+a.Key] = a
	}
	now := time.Now().Unix()
	for _, a := range active {
		k := a.Kind + "|" + a.Key
		if old, ok := byKey[k]; ok {
			delete(byKey, k)
			if old.Message != a.Message || old.Severity != a.Severity {
				_ = e.st.UpdateAlertMessage(old.ID, a.Severity, a.Message)
			}
			continue
		}
		a.OpenedAt = now
		if err := e.st.InsertAlert(&a); err != nil {
			return err
		}
		e.notify(cfg, d, a, false)
	}
	for _, a := range byKey {
		if !slices.Contains(kinds, a.Kind) {
			continue
		}
		if err := e.st.CloseAlert(a.ID, now); err != nil {
			return err
		}
		e.notify(cfg, d, a, true)
	}
	return nil
}

var sevRank = map[string]int{"info": 0, "warning": 1, "critical": 2}

func (e *Engine) notify(cfg Config, d *store.Device, a store.Alert, resolved bool) {
	if d.Muted || sevRank[a.Severity] < sevRank[cfg.NotifySeverity] {
		return
	}
	state := strings.ToUpper(a.Severity)
	if resolved {
		state = "RESOLVED"
	}
	subject := fmt.Sprintf("[NetWatch] %s: %s (%s) - %s", state, d.Name, d.IP, a.Message)
	go func() {
		if err := Send(cfg, subject, map[string]any{"state": state, "device": d.Name, "ip": d.IP, "type": d.Type, "alert": a}); err != nil {
			log.Printf("notify: %v", err)
		}
	}()
}

// Send delivers a message to every configured channel.
func Send(cfg Config, subject string, data map[string]any) error {
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject) // device names come from SNMP
	var errs []error
	if cfg.Webhook != "" {
		errs = append(errs, sendWebhook(cfg.Webhook, subject, data))
	}
	if cfg.SMTPHost != "" && cfg.SMTPTo != "" {
		errs = append(errs, sendMail(cfg, subject))
	}
	return errors.Join(errs...)
}

// sendWebhook posts JSON with a "text" field, which Slack, Teams, Mattermost
// and Google Chat incoming webhooks all display.
func sendWebhook(url, text string, data map[string]any) error {
	body := map[string]any{"text": text}
	for k, v := range data {
		body[k] = v
	}
	raw, _ := json.Marshal(body)
	c := http.Client{Timeout: 10 * time.Second}
	res, err := c.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("webhook: %w", err)
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("webhook: HTTP %d", res.StatusCode)
	}
	return nil
}

func sendMail(cfg Config, subject string) error {
	from := cfg.SMTPFrom
	if from == "" {
		from = cfg.SMTPUser
	}
	var to []string
	for _, t := range strings.Split(cfg.SMTPTo, ",") {
		if t = strings.TrimSpace(t); t != "" {
			to = append(to, t)
		}
	}
	msg := "From: " + from + "\r\nTo: " + strings.Join(to, ", ") + "\r\nSubject: " + subject +
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
		subject + "\r\n\r\nSent by NetWatch at " + time.Now().Format(time.RFC1123) + "\r\n"
	addr := net.JoinHostPort(cfg.SMTPHost, strconv.Itoa(cfg.SMTPPort))
	var auth smtp.Auth
	if cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", cfg.SMTPUser, cfg.SMTPPass, cfg.SMTPHost)
	}
	if cfg.SMTPPort != 465 {
		if err := smtp.SendMail(addr, auth, from, to, []byte(msg)); err != nil { // uses STARTTLS when offered
			return fmt.Errorf("email: %w", err)
		}
		return nil
	}
	// Port 465: implicit TLS.
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", addr, &tls.Config{ServerName: cfg.SMTPHost})
	if err != nil {
		return fmt.Errorf("email: %w", err)
	}
	c, err := smtp.NewClient(conn, cfg.SMTPHost)
	if err != nil {
		return fmt.Errorf("email: %w", err)
	}
	defer c.Close()
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("email auth: %w", err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("email: %w", err)
	}
	for _, t := range to {
		if err := c.Rcpt(t); err != nil {
			return fmt.Errorf("email: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("email: %w", err)
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("email: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("email: %w", err)
	}
	return c.Quit()
}
