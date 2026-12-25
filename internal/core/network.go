package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type deviceInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Port    int    `json:"port"`
	Version int    `json:"version"`
}
type pairRequest struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Port      int    `json:"port"`
	RequestID string `json:"requestId"`
}
type pairResult struct {
	RequestID string `json:"requestId"`
	Accepted  bool   `json:"accepted"`
}

func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func httpError(w http.ResponseWriter, code int, e error) {
	jsonOut(w, code, map[string]string{"error": e.Error()})
}
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(v)
}
func validID(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}
func allowedAddress(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return errors.New("请输入 IPv4:端口，例如 192.168.1.10:53317")
	}
	ip := net.ParseIP(host)
	p, e := strconv.Atoi(port)
	if ip == nil || ip.To4() == nil || (!ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast()) || e != nil || p < 1 || p > 65535 {
		return errors.New("仅允许局域网 IPv4 地址与有效端口")
	}
	return nil
}
func (a *App) client(p Peer, observed *string) *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 20 * time.Second}).DialContext, DisableKeepAlives: true, TLSHandshakeTimeout: 5 * time.Second, ExpectContinueTimeout: time.Second, ResponseHeaderTimeout: 30 * time.Second, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{a.cert}, InsecureSkipVerify: true, // Identity is verified against the explicitly approved certificate pin below.
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 0 {
				return errors.New("设备没有提供证书")
			}
			fp := fingerprint(s.PeerCertificates[0].Raw)
			if p.Fingerprint != "" && fp != p.Fingerprint {
				return errors.New("对方设备身份已改变，请取消配对后重新确认")
			}
			if p.ID != "" && s.PeerCertificates[0].Subject.CommonName != p.ID {
				return errors.New("设备 ID 与证书不符")
			}
			if observed != nil {
				*observed = fp
			}
			return nil
		}}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func (a *App) request(ctx context.Context, p Peer, method, path string, body any) (*http.Response, error) {
	if err := allowedAddress(p.Address); err != nil {
		return nil, err
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://"+p.Address+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return a.client(p, nil).Do(req)
}
func responseError(res *http.Response) error {
	defer res.Body.Close()
	var v struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&v)
	if v.Error == "" {
		v.Error = fmt.Sprintf("设备返回 HTTP %d", res.StatusCode)
	}
	return errors.New(v.Error)
}
func (a *App) Probe(address string) (Peer, error) { return a.probeDevice(address, "") }
func (a *App) probeDevice(address, expectedID string) (Peer, error) {
	address = strings.TrimSpace(strings.TrimPrefix(address, "https://"))
	if err := allowedAddress(address); err != nil {
		return Peer{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 7*time.Second)
	defer cancel()
	var fp string
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+address+"/v1/info", nil)
	a.mu.RLock()
	expected := a.peers[expectedID]
	a.mu.RUnlock()
	if !expected.Trusted {
		expected = Peer{ID: expectedID}
	}
	res, err := a.client(expected, &fp).Do(req)
	if err != nil {
		return Peer{}, err
	}
	if res.StatusCode != 200 {
		return Peer{}, responseError(res)
	}
	defer res.Body.Close()
	var info deviceInfo
	if err = json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&info); err != nil {
		return Peer{}, err
	}
	if (expectedID != "" && info.ID != expectedID) || info.Version != 1 || !validID(info.ID) || len(info.Name) > 200 || info.ID == a.ID {
		return Peer{}, errors.New("无效设备或不能连接自己")
	}
	if res.TLS == nil || len(res.TLS.PeerCertificates) == 0 || res.TLS.PeerCertificates[0].Subject.CommonName != info.ID {
		return Peer{}, errors.New("设备证书身份不匹配")
	}
	p := Peer{ID: info.ID, Name: info.Name, Address: address, Fingerprint: fp, Online: true, LastSeen: time.Now().UnixMilli()}
	a.peerUpdateMu.Lock()
	defer a.peerUpdateMu.Unlock()
	a.mu.Lock()
	old := a.peers[p.ID]
	p.Known = old.Known
	if old.Trusted {
		if old.Fingerprint != p.Fingerprint {
			a.mu.Unlock()
			return Peer{}, errors.New("已配对设备证书发生变化")
		}
		p.Trusted = true
	}
	a.peers[p.ID] = p
	a.revision++
	a.mu.Unlock()
	if p.Trusted {
		if err := a.savePeer(p); err != nil {
			return Peer{}, err
		}
	}
	return p, nil
}
func pairingCode(x, y string) string {
	v := []string{x, y}
	sort.Strings(v)
	h := sha256.Sum256([]byte(strings.Join(v, ":")))
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(h[:4])%1000000)
}
func (a *App) RequestPair(id string) (Pending, error) {
	a.mu.RLock()
	p, ok := a.peers[id]
	a.mu.RUnlock()
	if !ok {
		return Pending{}, errors.New("设备不在线，请重新搜索")
	}
	if p.Trusted {
		return Pending{}, errors.New("设备已配对")
	}
	verified, err := a.Probe(p.Address)
	if err != nil {
		return Pending{}, err
	}
	if verified.ID != id || verified.Fingerprint != p.Fingerprint {
		return Pending{}, errors.New("设备身份发生变化，请重新搜索")
	}
	pending := Pending{ID: randomID(), Peer: verified, Code: pairingCode(a.Fingerprint, p.Fingerprint), Expires: time.Now().Add(120 * time.Second).UnixMilli()}
	a.mu.Lock()
	for _, v := range a.pending {
		if v.Peer.ID == id && v.Expires > time.Now().UnixMilli() {
			a.mu.Unlock()
			return Pending{}, errors.New("已有配对申请，请先完成或等待超时")
		}
	}
	a.pending[pending.ID] = pending
	a.revision++
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	port := a.listener.Addr().(*net.TCPAddr).Port
	res, err := a.request(ctx, p, http.MethodPost, "/v1/pair", pairRequest{a.ID, a.DeviceName(), port, pending.ID})
	if err == nil {
		if res.StatusCode != 200 {
			err = responseError(res)
		} else {
			res.Body.Close()
		}
	}
	if err != nil {
		a.mu.Lock()
		delete(a.pending, pending.ID)
		a.revision++
		a.mu.Unlock()
		return Pending{}, err
	}
	return pending, nil
}
func (a *App) trust(p Peer) error {
	a.peerUpdateMu.Lock()
	defer a.peerUpdateMu.Unlock()
	p.Trusted = true
	p.Known = true
	p.Online = true
	p.LastSeen = time.Now().UnixMilli()
	if err := a.savePeer(p); err != nil {
		return err
	}
	a.mu.Lock()
	a.peers[p.ID] = p
	a.active = p.ID
	for id, v := range a.pending {
		if v.Peer.ID == p.ID {
			delete(a.pending, id)
		}
	}
	a.revision++
	a.mu.Unlock()
	return a.setSetting("active_peer", p.ID)
}
func (a *App) RespondPair(id string, accept bool) error {
	a.mu.RLock()
	p, ok := a.pending[id]
	a.mu.RUnlock()
	if !ok || !p.Incoming || p.Expires < time.Now().UnixMilli() {
		return errors.New("配对请求已过期")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	res, err := a.request(ctx, p.Peer, http.MethodPost, "/v1/pair-result", pairResult{id, accept})
	if err == nil {
		if res.StatusCode != 200 {
			err = responseError(res)
		} else {
			res.Body.Close()
		}
	}
	if err != nil {
		return err
	}
	if accept {
		return a.trust(p.Peer)
	}
	a.mu.Lock()
	delete(a.pending, id)
	a.revision++
	a.mu.Unlock()
	return nil
}
func (a *App) forget(id string) error {
	a.peerUpdateMu.Lock()
	defer a.peerUpdateMu.Unlock()
	return a.forgetLocked(id)
}
func (a *App) forgetLocked(id string) error {
	_, err := a.db.Exec("UPDATE peers SET trusted=0 WHERE id=?", id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	p := a.peers[id]
	p.Trusted = false
	p.Online = false
	a.peers[id] = p
	for _, j := range a.jobs {
		if j.peer == id {
			j.cancel()
		}
	}
	for key, v := range a.pending {
		if v.Peer.ID == id {
			delete(a.pending, key)
		}
	}
	a.revision++
	a.mu.Unlock()
	return nil
}
func (a *App) Disconnect(id string) error {
	a.mu.RLock()
	p, ok := a.peers[id]
	a.mu.RUnlock()
	if !ok {
		return errors.New("设备不存在")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 4*time.Second)
	defer cancel()
	res, _ := a.request(ctx, p, http.MethodPost, "/v1/disconnect", nil)
	if res != nil {
		res.Body.Close()
	}
	return a.forget(id)
}
func (a *App) authenticated(r *http.Request) (Peer, bool) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return Peer{}, false
	}
	cert := r.TLS.PeerCertificates[0]
	a.mu.RLock()
	p, ok := a.peers[cert.Subject.CommonName]
	a.mu.RUnlock()
	return p, ok && p.Trusted && p.Fingerprint == fingerprint(cert.Raw)
}
func (a *App) networkHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/info", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, 200, deviceInfo{a.ID, a.DeviceName(), a.listener.Addr().(*net.TCPAddr).Port, 1})
	})
	mux.HandleFunc("POST /v1/pair", func(w http.ResponseWriter, r *http.Request) {
		var v pairRequest
		if err := decodeJSON(w, r, &v); err != nil {
			httpError(w, 400, err)
			return
		}
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 || r.TLS.PeerCertificates[0].Subject.CommonName != v.ID || !validID(v.ID) || !validID(v.RequestID) || v.ID == a.ID || v.Port < 1 || v.Port > 65535 || len(v.Name) > 200 {
			httpError(w, 400, errors.New("无效配对请求"))
			return
		}
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		address := net.JoinHostPort(host, strconv.Itoa(v.Port))
		if err := allowedAddress(address); err != nil {
			httpError(w, 400, err)
			return
		}
		p := Peer{ID: v.ID, Name: v.Name, Address: address, Fingerprint: fingerprint(r.TLS.PeerCertificates[0].Raw), Online: true, LastSeen: time.Now().UnixMilli()}
		a.mu.Lock()
		if old := a.peers[v.ID]; old.Trusted {
			a.mu.Unlock()
			httpError(w, 409, errors.New("设备已配对，请先断开旧连接"))
			return
		}
		if len(a.pending) >= 16 {
			a.mu.Unlock()
			httpError(w, 429, errors.New("配对请求过多，请稍后重试"))
			return
		}
		for _, existing := range a.pending {
			if existing.Peer.ID == p.ID && existing.Expires > time.Now().UnixMilli() {
				a.mu.Unlock()
				httpError(w, 409, errors.New("配对正在进行"))
				return
			}
		}
		a.peers[p.ID] = p
		a.pending[v.RequestID] = Pending{ID: v.RequestID, Peer: p, Incoming: true, Code: pairingCode(a.Fingerprint, p.Fingerprint), Expires: time.Now().Add(120 * time.Second).UnixMilli()}
		a.revision++
		a.mu.Unlock()
		jsonOut(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /v1/pair-result", func(w http.ResponseWriter, r *http.Request) {
		var v pairResult
		if err := decodeJSON(w, r, &v); err != nil {
			httpError(w, 400, err)
			return
		}
		a.mu.RLock()
		p, ok := a.pending[v.RequestID]
		a.mu.RUnlock()
		if !ok || p.Incoming || p.Expires < time.Now().UnixMilli() || r.TLS == nil || len(r.TLS.PeerCertificates) == 0 || fingerprint(r.TLS.PeerCertificates[0].Raw) != p.Peer.Fingerprint {
			httpError(w, 403, errors.New("申请已过期或设备身份不匹配"))
			return
		}
		if v.Accepted {
			if err := a.trust(p.Peer); err != nil {
				httpError(w, 500, err)
				return
			}
		} else {
			a.mu.Lock()
			delete(a.pending, v.RequestID)
			a.revision++
			a.mu.Unlock()
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	})
	authed := func(fn func(http.ResponseWriter, *http.Request, Peer)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p, ok := a.authenticated(r)
			if !ok {
				httpError(w, 403, errors.New("设备未配对，请重新申请连接"))
				return
			}
			fn(w, r, p)
		}
	}
	mux.HandleFunc("GET /v1/ping", authed(func(w http.ResponseWriter, r *http.Request, p Peer) { jsonOut(w, 200, map[string]bool{"ok": true}) }))
	mux.HandleFunc("POST /v1/disconnect", authed(func(w http.ResponseWriter, r *http.Request, p Peer) {
		if err := a.forget(p.ID); err != nil {
			httpError(w, 500, err)
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /v1/text", authed(a.receiveText))
	mux.HandleFunc("POST /v1/file", authed(a.receiveFile))
	return a.trackHandler(mux)
}
func (a *App) heartbeat() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.mu.Lock()
			for id, p := range a.pending {
				if p.Expires < time.Now().UnixMilli() {
					delete(a.pending, id)
					a.revision++
				}
			}
			for id, p := range a.peers {
				if !p.Trusted && p.Online && time.Now().UnixMilli()-p.LastSeen > 30000 {
					p.Online = false
					a.peers[id] = p
					a.revision++
				}
			}
			peers := []Peer{}
			for _, p := range a.peers {
				if p.Trusted {
					peers = append(peers, p)
				}
			}
			a.mu.Unlock()
			for _, p := range peers {
				p := p
				a.startTask(func() {
					ctx, cancel := context.WithTimeout(a.ctx, 2500*time.Millisecond)
					defer cancel()
					res, err := a.request(ctx, p, http.MethodGet, "/v1/ping", nil)
					online := err == nil && res.StatusCode == 200
					revoked := err == nil && res.StatusCode == 403
					if res != nil {
						res.Body.Close()
					}
					if revoked {
						_ = a.forgetCurrent(p)
						return
					}
					a.mu.Lock()
					current := a.peers[p.ID]
					if current.Trusted && current.Fingerprint == p.Fingerprint && current.Address == p.Address {
						if current.Online != online {
							a.revision++
						}
						current.Online = online
						if online {
							current.LastSeen = time.Now().UnixMilli()
						}
						a.peers[p.ID] = current
					}
					a.mu.Unlock()
				})
			}
		}
	}
}

func (a *App) forgetCurrent(observed Peer) error {
	a.peerUpdateMu.Lock()
	defer a.peerUpdateMu.Unlock()
	a.mu.RLock()
	current := a.peers[observed.ID]
	a.mu.RUnlock()
	if current.Address != observed.Address || current.Fingerprint != observed.Fingerprint || !current.Trusted {
		return nil
	}
	return a.forgetLocked(observed.ID)
}
