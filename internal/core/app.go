package core

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"localfly/internal/i18n"
)

type Options struct {
	Root, Name, Listen string
	Discovery          bool
	Logger             *log.Logger
}
type Pending struct {
	ID       string `json:"id"`
	Peer     Peer   `json:"peer"`
	Code     string `json:"code"`
	Incoming bool   `json:"incoming"`
	Expires  int64  `json:"expires"`
}
type progress struct{ Done, Speed int64 }
type job struct {
	cancel context.CancelFunc
	peer   string
}
type App struct {
	db                                   *sql.DB
	Root, ID, Name, Address, Fingerprint string
	cert                                 tls.Certificate
	log                                  *log.Logger
	mu                                   sync.RWMutex
	peers                                map[string]Peer
	pending                              map[string]Pending
	progress                             map[string]progress
	jobs                                 map[string]job
	active                               string
	revision                             int64
	ctx                                  context.Context
	cancel                               context.CancelFunc
	server                               *http.Server
	listener                             net.Listener
	peerUpdateMu                         sync.Mutex
	discoveryWake                        chan struct{}
	discoveryEnabled                     bool
	discoveryError                       string
	sendSlots                            chan struct{}
	receiveSlots                         chan struct{}
	wg                                   sync.WaitGroup
	workMu                               sync.Mutex
	closing                              bool
	preferencesMu                        sync.Mutex
	preferences                          Preferences
	shortcutError                        string
	receivedEvents                       chan ReceivedEvent
	quickMu                              sync.Mutex
	quickSubmissions                     map[string]quickSubmission
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func fingerprint(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func (a *App) bump()                { a.mu.Lock(); a.revision++; a.mu.Unlock() }
func (a *App) startTask(fn func()) bool {
	a.workMu.Lock()
	defer a.workMu.Unlock()
	if a.closing {
		return false
	}
	a.wg.Add(1)
	go func() { defer a.wg.Done(); fn() }()
	return true
}

func (a *App) trackHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.workMu.Lock()
		if a.closing {
			a.workMu.Unlock()
			httpError(w, 503, errors.New("应用正在退出"))
			return
		}
		a.wg.Add(1)
		a.workMu.Unlock()
		defer a.wg.Done()
		next.ServeHTTP(w, r)
	})
}
func New(opts Options) (*App, error) {
	db, err := openStore(opts.Root)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{db: db, Root: opts.Root, log: opts.Logger, ctx: ctx, cancel: cancel, peers: map[string]Peer{}, pending: map[string]Pending{}, progress: map[string]progress{}, jobs: map[string]job{}, sendSlots: make(chan struct{}, 2), receiveSlots: make(chan struct{}, 4)}
	if a.log == nil {
		a.log = log.Default()
	}
	a.loadPreferences()
	a.receivedEvents = make(chan ReceivedEvent, 1)
	fail := func(e error) (*App, error) { cancel(); db.Close(); return nil, e }
	a.ID = a.setting("device_id")
	if a.ID == "" {
		a.ID = randomID()
		if err = a.setSetting("device_id", a.ID); err != nil {
			return fail(err)
		}
	}
	a.Name = a.setting("device_name")
	if opts.Name != "" {
		a.Name = opts.Name
	}
	if a.Name == "" {
		a.Name = defaultDeviceName()
	}
	// Migrate the old generated hostname default, preserving explicitly chosen names.
	host, _ := os.Hostname()
	if opts.Name == "" && a.setting("device_name_custom") != "true" && a.Name == strings.TrimSuffix(host, ".local") {
		a.Name = defaultDeviceName()
	}
	if opts.Name != "" {
		_ = a.setSetting("device_name_custom", "true")
	}
	if err = a.setSetting("device_name", a.Name); err != nil {
		return fail(err)
	}
	a.active = a.setting("active_peer")
	for _, dir := range []string{"tmp", "received", "sent"} {
		if err = os.MkdirAll(filepath.Join(a.Root, dir), 0700); err != nil {
			return fail(err)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(a.Root, "tmp"))
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(a.Root, "tmp", e.Name()))
	}
	if err = a.loadIdentity(); err != nil {
		return fail(err)
	}
	rows, err := db.Query("SELECT id,name,address,fingerprint,trusted FROM peers")
	if err != nil {
		return fail(err)
	}
	for rows.Next() {
		var p Peer
		if err = rows.Scan(&p.ID, &p.Name, &p.Address, &p.Fingerprint, &p.Trusted); err != nil {
			rows.Close()
			return fail(err)
		}
		p.Known = true
		a.peers[p.ID] = p
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fail(err)
	}
	listen := opts.Listen
	if listen == "" {
		port := a.setting("listen_port")
		if port == "" {
			port = "0"
		}
		listen = ":" + port
	}
	ln, err := net.Listen("tcp4", listen)
	if err != nil && opts.Listen == "" {
		ln, err = net.Listen("tcp4", ":0")
	}
	if err != nil {
		return fail(err)
	}
	a.listener = ln
	port := ln.Addr().(*net.TCPAddr).Port
	_ = a.setSetting("listen_port", strconv.Itoa(port))
	a.Address = net.JoinHostPort(localIP(), strconv.Itoa(port))
	if host, _, e := net.SplitHostPort(opts.Listen); e == nil && host != "" && host != "0.0.0.0" {
		a.Address = net.JoinHostPort(host, strconv.Itoa(port))
	}
	a.server = &http.Server{Handler: a.networkHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 32 << 10, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{a.cert}, ClientAuth: tls.RequestClientCert}}
	a.startTask(func() {
		if e := a.server.Serve(tls.NewListener(ln, a.server.TLSConfig)); e != nil && e != http.ErrServerClosed {
			a.log.Printf("network: %v", e)
		}
	})
	if opts.Discovery {
		a.startDiscovery(port)
	}
	a.startTask(a.heartbeat)
	return a, nil
}
func (a *App) loadIdentity() error {
	cp, kp := filepath.Join(a.Root, "identity.pem"), filepath.Join(a.Root, "identity-key.pem")
	_, ce := os.Stat(cp)
	_, ke := os.Stat(kp)
	if os.IsNotExist(ce) && os.IsNotExist(ke) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if err != nil {
			return err
		}
		template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: a.ID}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(20, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, DNSNames: []string{"localfly.local"}}
		der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
		if err != nil {
			return err
		}
		priv, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return err
		}
		if err = os.WriteFile(kp, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv}), 0600); err != nil {
			return err
		}
		if err = os.WriteFile(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
			return err
		}
	}
	cert, err := tls.LoadX509KeyPair(cp, kp)
	if err != nil {
		return fmt.Errorf("读取设备身份失败（请保留原始密钥）: %w", err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return err
	}
	if leaf.Subject.CommonName != a.ID {
		return errors.New("设备身份与数据库不匹配")
	}
	a.cert = cert
	a.Fingerprint = fingerprint(cert.Certificate[0])
	return nil
}
func localIP() string {
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil && ipnet.IP.IsPrivate() {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}
func (a *App) Close() error {
	a.workMu.Lock()
	a.closing = true
	a.workMu.Unlock()
	a.cancel()

	if a.server != nil {
		_ = a.server.Close()
	}
	a.wg.Wait()
	return a.db.Close()
}
func (a *App) Active() string { a.mu.RLock(); defer a.mu.RUnlock(); return a.active }
func (a *App) SetActive(id string) error {
	a.mu.Lock()
	if _, ok := a.peers[id]; !ok {
		a.mu.Unlock()
		return errors.New("设备不存在")
	}
	a.active = id
	a.revision++
	a.mu.Unlock()
	return a.setSetting("active_peer", id)
}

type State struct {
	SystemLanguage   string                  `json:"systemLanguage"`
	ID               string                  `json:"id"`
	Name             string                  `json:"name"`
	Address          string                  `json:"address"`
	Root             string                  `json:"root"`
	Active           string                  `json:"active"`
	Revision         int64                   `json:"revision"`
	Peers            []Peer                  `json:"peers"`
	Pending          []Pending               `json:"pending"`
	Transfers        map[string]progressJSON `json:"transfers"`
	Preferences      Preferences             `json:"preferences"`
	ShortcutError    string                  `json:"shortcutError"`
	DiscoveryEnabled bool                    `json:"discoveryEnabled"`
	DiscoveryError   string                  `json:"discoveryError"`
}
type progressJSON struct {
	Done  int64 `json:"done"`
	Speed int64 `json:"speed"`
}

func (a *App) State() State {
	a.mu.RLock()
	defer a.mu.RUnlock()
	s := State{ID: a.ID, Name: a.Name, Address: a.Address, Root: a.Root, Active: a.active, Revision: a.revision, Peers: []Peer{}, Pending: []Pending{}, Transfers: map[string]progressJSON{}}
	s.SystemLanguage = i18n.SystemLanguage()
	s.Preferences = a.preferences
	s.ShortcutError = a.shortcutError
	s.DiscoveryEnabled = a.discoveryEnabled
	s.DiscoveryError = a.discoveryError
	now := time.Now().UnixMilli()
	for _, p := range a.peers {
		if !p.Known && !p.Trusted && now-p.LastSeen > 90000 {
			continue
		}
		s.Peers = append(s.Peers, p)
	}
	for _, p := range a.pending {
		if p.Expires > now {
			s.Pending = append(s.Pending, p)
		}
	}
	for id, p := range a.progress {
		s.Transfers[id] = progressJSON{p.Done, p.Speed}
	}
	sort.Slice(s.Peers, func(i, j int) bool {
		if s.Peers[i].Trusted != s.Peers[j].Trusted {
			return s.Peers[i].Trusted
		}
		return s.Peers[i].Name < s.Peers[j].Name
	})
	return s
}

func defaultDeviceName() string {
	if current, err := user.Current(); err == nil && current.Username != "" {
		return current.Username
	}
	if name := os.Getenv("USER"); name != "" {
		return name
	}
	if name := os.Getenv("USERNAME"); name != "" {
		return name
	}
	name, _ := os.Hostname()
	if name == "" {
		return "我的电脑"
	}
	return strings.TrimSuffix(name, ".local")
}
func (a *App) DeviceName() string { a.mu.RLock(); defer a.mu.RUnlock(); return a.Name }
func (a *App) Rename(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || strings.ContainsAny(name, "\r\n\x00") {
		return errors.New("名称不能为空，最长 100 字节，且不能包含换行")
	}
	a.peerUpdateMu.Lock()
	defer a.peerUpdateMu.Unlock()
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES('device_name',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", name); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES('device_name_custom','true') ON CONFLICT(key) DO UPDATE SET value=excluded.value"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.mu.Lock()
	a.Name = name
	a.revision++
	a.mu.Unlock()
	a.RequestDiscovery()
	return nil
}
