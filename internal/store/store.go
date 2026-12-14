// Package store persists devices, history, alerts and settings in SQLite.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/soimthe1/netwatch/internal/snmp"
	_ "modernc.org/sqlite"
)

// Device is a monitored host. It is stored as JSON; only ip is indexed.
type Device struct {
	ID          int64   `json:"id"`
	IP          string  `json:"ip"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	TypeLocked  bool    `json:"typeLocked"` // user picked the type; don't reclassify
	Vendor      string  `json:"vendor"`
	Model       string  `json:"model"`
	Serial      string  `json:"serial"`
	MAC         string  `json:"mac"`
	SysName     string  `json:"sysName"`
	SysDescr    string  `json:"sysDescr"`
	SysObjectID string  `json:"sysObjectId"`
	Location    string  `json:"location"`
	Contact     string  `json:"contact"`
	Notes       string  `json:"notes"`
	CredID      int64   `json:"credId"`
	Status      string  `json:"status"` // up, down, unknown
	SNMPOK      bool    `json:"snmpOk"`
	LatencyMs   float64 `json:"latencyMs"` // -1 when ping failed
	UptimeSec   int64   `json:"uptimeSec"`
	CPU         float64 `json:"cpu"` // -1 unknown
	Mem         float64 `json:"mem"` // -1 unknown
	Muted       bool    `json:"muted"`
	FirstSeen   int64   `json:"firstSeen"`
	LastSeen    int64   `json:"lastSeen"`
	LastPolled  int64   `json:"lastPolled"`
	DownCount   int     `json:"downCount"`
	Details     Details `json:"details"`
}

// Details is the latest collected snapshot.
type Details struct {
	Interfaces []snmp.Iface    `json:"interfaces,omitempty"`
	Printer    *snmp.Printer   `json:"printer,omitempty"`
	Sensors    []snmp.Sensor   `json:"sensors,omitempty"`
	Neighbors  []snmp.Neighbor `json:"neighbors,omitempty"`
}

// Sample is one poll result for charts.
type Sample struct {
	TS      int64   `json:"ts"`
	Up      bool    `json:"up"`
	Latency float64 `json:"latency"`
	CPU     float64 `json:"cpu"`
	Mem     float64 `json:"mem"`
	Pages   int64   `json:"pages"`
}

// SupplySample is one supply level reading.
type SupplySample struct {
	TS   int64   `json:"ts"`
	Name string  `json:"name"`
	Pct  float64 `json:"pct"`
}

// Alert is an open or closed problem on a device.
type Alert struct {
	ID         int64  `json:"id"`
	DeviceID   int64  `json:"deviceId"`
	Kind       string `json:"kind"`
	Key        string `json:"key"`
	Severity   string `json:"severity"` // critical, warning, info
	Message    string `json:"message"`
	OpenedAt   int64  `json:"openedAt"`
	ClosedAt   int64  `json:"closedAt"`
	Acked      bool   `json:"acked"`
	DeviceName string `json:"deviceName,omitempty"`
	DeviceIP   string `json:"deviceIp,omitempty"`
}

// Event is an entry in the activity log.
type Event struct {
	ID       int64  `json:"id"`
	TS       int64  `json:"ts"`
	DeviceID int64  `json:"deviceId"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
}

type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS kv (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS devices (id INTEGER PRIMARY KEY, ip TEXT NOT NULL UNIQUE, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS samples (device_id INTEGER, ts INTEGER, up INTEGER, latency REAL, cpu REAL, mem REAL, pages INTEGER);
CREATE INDEX IF NOT EXISTS samples_dev_ts ON samples(device_id, ts);
CREATE TABLE IF NOT EXISTS supply_samples (device_id INTEGER, ts INTEGER, name TEXT, pct REAL);
CREATE INDEX IF NOT EXISTS supply_dev_ts ON supply_samples(device_id, ts);
CREATE TABLE IF NOT EXISTS alerts (id INTEGER PRIMARY KEY, device_id INTEGER, kind TEXT, key TEXT, severity TEXT,
  message TEXT, opened_at INTEGER, closed_at INTEGER NOT NULL DEFAULT 0, acked INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS alerts_open ON alerts(closed_at, device_id);
CREATE TABLE IF NOT EXISTS events (id INTEGER PRIMARY KEY, ts INTEGER, device_id INTEGER, kind TEXT, message TEXT);
`

// Open opens or creates the database file.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// ponytail: one connection serialises all access; fine for thousands of devices.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Get loads a JSON value into v. It reports false when the key is absent.
func (s *Store) Get(key string, v any) (bool, error) {
	var raw string
	err := s.db.QueryRow(`SELECT value FROM kv WHERE key=?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

// Set stores v as JSON under key.
func (s *Store) Set(key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, string(raw))
	return err
}

func scanDevice(id int64, raw string) (*Device, error) {
	d := &Device{}
	if err := json.Unmarshal([]byte(raw), d); err != nil {
		return nil, err
	}
	d.ID = id
	return d, nil
}

func (s *Store) Devices() ([]*Device, error) {
	rows, err := s.db.Query(`SELECT id, data FROM devices ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Device{}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		d, err := scanDevice(id, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) device(q string, arg any) (*Device, error) {
	var id int64
	var raw string
	err := s.db.QueryRow(`SELECT id, data FROM devices WHERE `+q, arg).Scan(&id, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return scanDevice(id, raw)
}

// Device returns nil, nil when id does not exist.
func (s *Store) Device(id int64) (*Device, error) { return s.device("id=?", id) }

// DeviceByIP returns nil, nil when ip is unknown.
func (s *Store) DeviceByIP(ip string) (*Device, error) { return s.device("ip=?", ip) }

// SaveDevice inserts (ID 0) or updates d.
func (s *Store) SaveDevice(d *Device) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if d.ID == 0 {
		res, err := s.db.Exec(`INSERT INTO devices(ip,data) VALUES(?,?)`, d.IP, string(raw))
		if err != nil {
			return err
		}
		d.ID, err = res.LastInsertId()
		return err
	}
	_, err = s.db.Exec(`UPDATE devices SET ip=?, data=? WHERE id=?`, d.IP, string(raw), d.ID)
	return err
}

// DeleteDevice removes the device and its history.
func (s *Store) DeleteDevice(id int64) error {
	for _, q := range []string{
		`DELETE FROM devices WHERE id=?`, `DELETE FROM samples WHERE device_id=?`,
		`DELETE FROM supply_samples WHERE device_id=?`, `DELETE FROM alerts WHERE device_id=?`,
		`DELETE FROM events WHERE device_id=?`,
	} {
		if _, err := s.db.Exec(q, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AddSample(id int64, x Sample) error {
	_, err := s.db.Exec(`INSERT INTO samples VALUES(?,?,?,?,?,?,?)`, id, x.TS, x.Up, x.Latency, x.CPU, x.Mem, x.Pages)
	return err
}

func (s *Store) Samples(id, since int64) ([]Sample, error) {
	rows, err := s.db.Query(`SELECT ts, up, latency, cpu, mem, pages FROM samples WHERE device_id=? AND ts>=? ORDER BY ts`, id, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sample{}
	for rows.Next() {
		var x Sample
		if err := rows.Scan(&x.TS, &x.Up, &x.Latency, &x.CPU, &x.Mem, &x.Pages); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Availability returns the share of successful polls since ts, per device.
func (s *Store) Availability(since int64) (map[int64]float64, error) {
	rows, err := s.db.Query(`SELECT device_id, AVG(up) FROM samples WHERE ts>=? GROUP BY device_id`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]float64{}
	for rows.Next() {
		var id int64
		var avg float64
		if err := rows.Scan(&id, &avg); err != nil {
			return nil, err
		}
		out[id] = avg * 100
	}
	return out, rows.Err()
}

func (s *Store) AddSupplySamples(id, ts int64, supplies []snmp.Supply) error {
	for _, x := range supplies {
		if x.Pct < 0 {
			continue
		}
		if _, err := s.db.Exec(`INSERT INTO supply_samples VALUES(?,?,?,?)`, id, ts, x.Name, x.Pct); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SupplySamples(id, since int64) ([]SupplySample, error) {
	rows, err := s.db.Query(`SELECT ts, name, pct FROM supply_samples WHERE device_id=? AND ts>=? ORDER BY ts`, id, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SupplySample{}
	for rows.Next() {
		var x SupplySample
		if err := rows.Scan(&x.TS, &x.Name, &x.Pct); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// OpenAlerts returns open alerts for one device (deviceID>0) or all devices.
func (s *Store) OpenAlerts(deviceID int64) ([]Alert, error) {
	q, args := `closed_at=0`, []any{}
	if deviceID > 0 {
		q, args = q+` AND device_id=?`, append(args, deviceID)
	}
	return s.alerts(q+` ORDER BY opened_at DESC`, args...)
}

// RecentAlerts returns the latest alerts, open and closed.
func (s *Store) RecentAlerts(deviceID int64, limit int) ([]Alert, error) {
	if deviceID > 0 {
		return s.alerts(`device_id=? ORDER BY opened_at DESC LIMIT ?`, deviceID, limit)
	}
	return s.alerts(`1=1 ORDER BY opened_at DESC LIMIT ?`, limit)
}

func (s *Store) alerts(where string, args ...any) ([]Alert, error) {
	rows, err := s.db.Query(`SELECT id, device_id, kind, key, severity, message, opened_at, closed_at, acked FROM alerts WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		var a Alert
		if err := rows.Scan(&a.ID, &a.DeviceID, &a.Kind, &a.Key, &a.Severity, &a.Message, &a.OpenedAt, &a.ClosedAt, &a.Acked); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) InsertAlert(a *Alert) error {
	res, err := s.db.Exec(`INSERT INTO alerts(device_id,kind,key,severity,message,opened_at) VALUES(?,?,?,?,?,?)`,
		a.DeviceID, a.Kind, a.Key, a.Severity, a.Message, a.OpenedAt)
	if err != nil {
		return err
	}
	a.ID, err = res.LastInsertId()
	return err
}

func (s *Store) UpdateAlertMessage(id int64, severity, msg string) error {
	_, err := s.db.Exec(`UPDATE alerts SET severity=?, message=? WHERE id=?`, severity, msg, id)
	return err
}

func (s *Store) CloseAlert(id, ts int64) error {
	_, err := s.db.Exec(`UPDATE alerts SET closed_at=? WHERE id=?`, ts, id)
	return err
}

func (s *Store) AckAlert(id int64) error {
	_, err := s.db.Exec(`UPDATE alerts SET acked=1 WHERE id=?`, id)
	return err
}

func (s *Store) AddEvent(deviceID int64, kind, msg string) error {
	_, err := s.db.Exec(`INSERT INTO events(ts,device_id,kind,message) VALUES(?,?,?,?)`, time.Now().Unix(), deviceID, kind, msg)
	return err
}

func (s *Store) Events(deviceID int64, limit int) ([]Event, error) {
	q, args := `SELECT id, ts, device_id, kind, message FROM events`, []any{}
	if deviceID > 0 {
		q, args = q+` WHERE device_id=?`, append(args, deviceID)
	}
	rows, err := s.db.Query(q+` ORDER BY id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.TS, &e.DeviceID, &e.Kind, &e.Message); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Prune deletes history older than before (unix seconds).
func (s *Store) Prune(before int64) error {
	for _, q := range []string{
		`DELETE FROM samples WHERE ts<?`, `DELETE FROM supply_samples WHERE ts<?`,
		`DELETE FROM alerts WHERE closed_at>0 AND closed_at<?`, `DELETE FROM events WHERE ts<?`,
	} {
		if _, err := s.db.Exec(q, before); err != nil {
			return err
		}
	}
	return nil
}
