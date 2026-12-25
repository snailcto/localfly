package core

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Message struct {
	ID        string `json:"id"`
	PeerID    string `json:"peerId"`
	Direction string `json:"direction"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Name      string `json:"name"`
	Path      string `json:"-"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	Status    string `json:"status"`
	Error     string `json:"error"`
	Created   int64  `json:"created"`
	Done      int64  `json:"done"`
	Speed     int64  `json:"speed"`
}

type Peer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Address     string `json:"address"`
	Fingerprint string `json:"-"`
	Trusted     bool   `json:"trusted"`
	Known       bool   `json:"known"`
	Online      bool   `json:"online"`
	LastSeen    int64  `json:"lastSeen"`
}

func openStore(root string) (*sql.DB, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(root, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(root, "localfly.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	err = file.Chmod(0600)
	file.Close()
	if err != nil {
		return nil, err
	}
	// Use an escaped file URI, including for Windows drive letters and paths
	// containing spaces, Unicode, '?' or '#'. Pragmas apply to every connection.
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if filepath.VolumeName(path) != "" {
		uri.Path = "/" + uri.Path
	}
	query := url.Values{"_pragma": {"journal_mode(WAL)", "foreign_keys(1)", "busy_timeout(5000)"}}
	uri.RawQuery = query.Encode()
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY,value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS peers (id TEXT PRIMARY KEY,name TEXT NOT NULL,address TEXT NOT NULL,fingerprint TEXT NOT NULL,trusted INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS messages (
 id TEXT PRIMARY KEY,peer_id TEXT NOT NULL,direction TEXT NOT NULL,kind TEXT NOT NULL,
 text TEXT NOT NULL DEFAULT '',name TEXT NOT NULL DEFAULT '',path TEXT NOT NULL DEFAULT '',mime TEXT NOT NULL DEFAULT '',
 size INTEGER NOT NULL DEFAULT 0,status TEXT NOT NULL,error TEXT NOT NULL DEFAULT '',created INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS messages_peer_time ON messages(peer_id,created DESC,id DESC);
UPDATE messages SET status='failed',error='应用退出时传输未完成，请重试' WHERE status IN ('queued','sending','receiving');`)
	if err != nil {
		db.Close()
		return nil, err
	}
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		_ = os.Chmod(p, 0600)
	}
	return db, nil
}

func (a *App) setting(key string) string {
	var v string
	_ = a.db.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&v)
	return v
}
func (a *App) setSetting(key, value string) error {
	_, err := a.db.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}
func (a *App) savePeer(p Peer) error {
	_, err := a.db.Exec("INSERT INTO peers(id,name,address,fingerprint,trusted) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,address=excluded.address,fingerprint=excluded.fingerprint,trusted=excluded.trusted", p.ID, p.Name, p.Address, p.Fingerprint, p.Trusted)
	return err
}

func (a *App) insertMessage(m Message) error {
	_, err := a.db.Exec("INSERT INTO messages(id,peer_id,direction,kind,text,name,path,mime,size,status,error,created) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", m.ID, m.PeerID, m.Direction, m.Kind, m.Text, m.Name, m.Path, m.MIME, m.Size, m.Status, m.Error, m.Created)
	if err == nil {
		a.bump()
	}
	return err
}
func (a *App) finish(id, status, detail, path string) error {
	_, err := a.db.Exec("UPDATE messages SET status=?,error=?,path=CASE WHEN ?='' THEN path ELSE ? END WHERE id=?", status, detail, path, path, id)
	if err != nil {
		a.log.Printf("save transfer: %v", err)
	}
	a.mu.Lock()
	delete(a.progress, id)
	a.revision++
	a.mu.Unlock()
	return err
}

const messageColumns = "id,peer_id,direction,kind,text,name,path,mime,size,status,error,created"

type scanner interface{ Scan(...any) error }

func scanMessage(row scanner) (Message, error) {
	var m Message
	err := row.Scan(&m.ID, &m.PeerID, &m.Direction, &m.Kind, &m.Text, &m.Name, &m.Path, &m.MIME, &m.Size, &m.Status, &m.Error, &m.Created)
	return m, err
}
func (a *App) Message(id string) (Message, error) {
	return scanMessage(a.db.QueryRow("SELECT "+messageColumns+" FROM messages WHERE id=?", id))
}
func (a *App) Messages(peer, before string) ([]Message, error) {
	var created int64 = time.Now().Add(24 * time.Hour).UnixMilli()
	if before != "" {
		m, e := a.Message(before)
		if e != nil || m.PeerID != peer {
			return nil, errors.New("无效历史游标")
		}
		created = m.Created
	}
	rows, err := a.db.Query("SELECT "+messageColumns+" FROM messages WHERE peer_id=? AND (created<? OR (created=? AND id<?)) ORDER BY created DESC,id DESC LIMIT 80", peer, created, created, func() string {
		if before == "" {
			return "~"
		}
		return before
	}())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Message{}
	for rows.Next() {
		m, e := scanMessage(rows)
		if e != nil {
			return nil, e
		}
		a.mu.RLock()
		if p, ok := a.progress[m.ID]; ok {
			m.Done = p.Done
			m.Speed = p.Speed
		}
		a.mu.RUnlock()
		result = append(result, m)
	}
	return result, rows.Err()
}
