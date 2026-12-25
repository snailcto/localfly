package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"localfly/internal/platform"
)

type fileMeta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	MIME string `json:"mime"`
}
type textMeta struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 240 && !strings.ContainsAny(name, "/\\\x00\r\n") && filepath.Base(name) == name
}
func (a *App) target(id string) (Peer, error) {
	a.mu.RLock()
	p, ok := a.peers[id]
	a.mu.RUnlock()
	if !ok || !p.Trusted {
		return Peer{}, errors.New("请先配对目标设备")
	}
	if !p.Online {
		return Peer{}, errors.New("目标设备离线，恢复连接后再发送")
	}
	return p, nil
}
func (a *App) registerJob(id, peer string, ctx context.Context) (context.Context, func(), error) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	a.mu.Lock()
	if _, ok := a.jobs[id]; ok {
		a.mu.Unlock()
		stop()
		cancel()
		return nil, nil, errors.New("此资源正在传输")
	}
	a.jobs[id] = job{cancel, peer}
	a.mu.Unlock()
	return ctx, func() { stop(); cancel(); a.mu.Lock(); delete(a.jobs, id); a.mu.Unlock() }, nil
}
func (a *App) Cancel(id string) error {
	a.mu.RLock()
	j, ok := a.jobs[id]
	a.mu.RUnlock()
	if !ok {
		return errors.New("传输已结束")
	}
	j.cancel()
	return nil
}
func (a *App) SendText(peer, text string) (string, error) {
	if _, err := a.target(peer); err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" || len(text) > 1<<20 {
		return "", errors.New("文字不能为空或超过 1 MB")
	}
	m := Message{ID: randomID(), PeerID: peer, Direction: "out", Kind: "text", Text: text, Status: "queued", Created: time.Now().UnixMilli()}
	if err := a.insertMessage(m); err != nil {
		return "", err
	}
	if err := a.queue(m, ""); err != nil {
		return "", err
	}
	return m.ID, nil
}
func (a *App) SendPaths(peer string, paths []string) ([]string, error) {
	if _, err := a.target(peer); err != nil {
		return nil, err
	}
	if len(paths) == 0 || len(paths) > 200 {
		return nil, errors.New("每次请选择 1 至 200 个文件")
	}
	// Validate the whole selection before sending any item.
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s 不是普通文件，请先压缩文件夹", filepath.Base(path))
		}
		if !validName(info.Name()) {
			return nil, errors.New("文件名无效或过长")
		}
	}
	ids := []string{}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return ids, err
		}
		m := Message{ID: randomID(), PeerID: peer, Direction: "out", Kind: "file", Name: info.Name(), Size: info.Size(), MIME: mime.TypeByExtension(strings.ToLower(filepath.Ext(path))), Status: "queued", Created: time.Now().UnixMilli()}
		if err = a.insertMessage(m); err != nil {
			return ids, err
		}
		if err = a.queue(m, path); err != nil {
			return ids, err
		}
		ids = append(ids, m.ID)
	}
	return ids, nil
}
func (a *App) Upload(peer, name string, size int64, body io.Reader) (string, error) {
	if _, err := a.target(peer); err != nil {
		return "", err
	}
	if !validName(name) || size < 0 || size > 1<<40 {
		return "", errors.New("无效文件")
	}
	if err := checkSpace(a.Root, size); err != nil {
		return "", err
	}
	id := randomID()
	dir := filepath.Join(a.Root, "sent", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(body, size+1))
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil || n != size {
		os.RemoveAll(dir)
		return "", errors.New("本地文件读取不完整")
	}
	m := Message{ID: id, PeerID: peer, Direction: "out", Kind: "file", Name: name, Size: n, Path: path, MIME: mime.TypeByExtension(strings.ToLower(filepath.Ext(name))), Status: "queued", Created: time.Now().UnixMilli()}
	if err = a.insertMessage(m); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if err = a.queue(m, ""); err != nil {
		return "", err
	}
	return id, nil
}
func (a *App) Retry(id string) error {
	m, err := a.Message(id)
	if err != nil {
		return err
	}
	if m.Direction != "out" || (m.Status != "failed" && m.Status != "cancelled") {
		return errors.New("只能重试失败或取消的发送")
	}
	if _, err = a.target(m.PeerID); err != nil {
		return err
	}
	if m.Kind == "file" {
		if _, err = os.Stat(m.Path); err != nil {
			return errors.New("本地快照不存在，请重新选择文件")
		}
	}
	return a.queue(m, "")
}
func (a *App) queue(m Message, source string) error {
	ctx, done, err := a.registerJob(m.ID, m.PeerID, a.ctx)
	if err != nil {
		return err
	}
	a.finish(m.ID, "queued", "", "")
	if !a.startTask(func() {
		defer done()
		var err error
		select {
		case a.sendSlots <- struct{}{}:
			defer func() { <-a.sendSlots }()
		case <-ctx.Done():
			a.finish(m.ID, "cancelled", "传输已取消", "")
			return
		}
		if source != "" {
			m.Path, err = a.snapshot(ctx, m, source)
			if err == nil {
				info, e := os.Stat(m.Path)
				if e != nil {
					err = e
				} else {
					m.Size = info.Size()
					_, err = a.db.Exec("UPDATE messages SET path=?,size=? WHERE id=?", m.Path, m.Size, m.ID)
				}
			}
		}
		if err == nil {
			a.finish(m.ID, "sending", "", "")
			if m.Kind == "text" {
				err = a.sendText(ctx, m)
			} else {
				err = a.sendFile(ctx, m)
			}
		}
		if err != nil {
			status := "failed"
			if ctx.Err() != nil {
				status = "cancelled"
			}
			a.finish(m.ID, status, friendlyError(err), "")
		} else {
			a.finish(m.ID, "sent", "", "")
		}
	}) {
		done()
		a.finish(m.ID, "failed", "应用正在退出", "")
		return errors.New("应用正在退出")
	}
	return nil
}
func friendlyError(err error) string {
	if errors.Is(err, context.Canceled) {
		return "传输已取消"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "连接超时，请检查网络"
	}
	s := err.Error()
	if len(s) > 400 {
		s = s[:400]
	}
	return s
}
func (a *App) snapshot(ctx context.Context, m Message, source string) (string, error) {
	in, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("只支持普通文件")
	}
	if err = checkSpace(a.Root, info.Size()); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Join(a.Root, "tmp"), "snapshot-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	n, copyErr := copyContext(ctx, tmp, io.LimitReader(in, info.Size()+1), nil)
	err = copyErr
	after, statErr := in.Stat()
	if err == nil && (statErr != nil || n != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime())) {
		err = errors.New("源文件在准备期间发生变化，请重新发送")
	}
	if err == nil {
		err = tmp.Sync()
	}
	ce := tmp.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return "", err
	}
	dir := filepath.Join(a.Root, "sent", m.ID)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, m.Name)
	if err = os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}
func (a *App) sendText(ctx context.Context, m Message) error {
	p, err := a.target(m.PeerID)
	if err != nil {
		return err
	}
	res, err := a.request(ctx, p, http.MethodPost, "/v1/text", textMeta{m.ID, m.Text})
	if err != nil {
		return err
	}
	if res.StatusCode != 200 {
		return responseError(res)
	}
	res.Body.Close()
	return nil
}

type countingReader struct {
	io.Reader
	fn func(int64)
	n  int64
}

func (r *countingReader) Read(b []byte) (int, error) {
	n, e := r.Reader.Read(b)
	r.n += int64(n)
	r.fn(r.n)
	return n, e
}
func (a *App) progressFunc(id string) func(int64) {
	start, last := time.Now(), time.Time{}
	return func(n int64) {
		now := time.Now()
		if now.Sub(last) < 100*time.Millisecond {
			return
		}
		last = now
		speed := int64(float64(n) / now.Sub(start).Seconds())
		a.mu.Lock()
		a.progress[id] = progress{n, speed}
		a.mu.Unlock()
	}
}
func (a *App) sendFile(ctx context.Context, m Message) error {
	p, err := a.target(m.PeerID)
	if err != nil {
		return err
	}
	f, err := os.Open(m.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	meta, _ := json.Marshal(fileMeta{m.ID, m.Name, m.Size, m.MIME})
	var body io.Reader = &countingReader{Reader: f, fn: a.progressFunc(m.ID)}
	if m.Size == 0 {
		body = http.NoBody
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+p.Address+"/v1/file", body)
	if err != nil {
		return err
	}
	req.ContentLength = m.Size
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-LocalFly-Resource", base64.RawURLEncoding.EncodeToString(meta))
	// Let a receiver acknowledge an already-complete resource (or reject it)
	// before uploading the body. Otherwise Linux can reset a large in-flight
	// upload while returning that early response, breaking idempotent retries.
	if m.Size > 0 {
		req.Header.Set("Expect", "100-continue")
	}
	res, err := a.client(p, nil).Do(req)
	if err != nil {
		return err
	}
	if res.StatusCode != 200 {
		return responseError(res)
	}
	res.Body.Close()
	return nil
}
func (a *App) receiveText(w http.ResponseWriter, r *http.Request, p Peer) {
	var v textMeta
	if err := decodeJSON(w, r, &v); err != nil {
		httpError(w, 400, err)
		return
	}
	if !validID(v.ID) || strings.TrimSpace(v.Text) == "" || len(v.Text) > 1<<20 {
		httpError(w, 400, errors.New("无效文字消息"))
		return
	}
	if m, err := a.Message(v.ID); err == nil {
		if m.PeerID == p.ID && m.Direction == "in" && m.Kind == "text" && m.Text == v.Text {
			jsonOut(w, 200, map[string]bool{"ok": true})
			return
		}
		httpError(w, 409, errors.New("资源 ID 冲突"))
		return
	}
	m := Message{ID: v.ID, PeerID: p.ID, Direction: "in", Kind: "text", Text: v.Text, Status: "received", Created: time.Now().UnixMilli()}
	if err := a.insertMessage(m); err != nil {
		httpError(w, 500, err)
		return
	}
	a.notifyReceived(v.ID, p.ID)
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func checkSpace(path string, size int64) error {
	available, err := platform.AvailableSpace(path)
	if err != nil {
		return err
	}
	if size < 0 || uint64(size) > available || available-uint64(size) < 32<<20 {
		return errors.New("磁盘可用空间不足（至少保留 32 MB）")
	}
	return nil
}
func (a *App) receiveFile(w http.ResponseWriter, r *http.Request, p Peer) {
	b, err := base64.RawURLEncoding.DecodeString(r.Header.Get("X-LocalFly-Resource"))
	var v fileMeta
	if err != nil || len(b) > 4096 || json.Unmarshal(b, &v) != nil || !validID(v.ID) || !validName(v.Name) || v.Size < 0 || v.Size > 1<<40 || v.Size != r.ContentLength {
		httpError(w, 400, errors.New("文件元数据无效"))
		return
	}
	select {
	case a.receiveSlots <- struct{}{}:
		defer func() { <-a.receiveSlots }()
	default:
		httpError(w, 429, errors.New("正在接收的文件过多，请稍后重试"))
		return
	}
	ctx, done, err := a.registerJob(v.ID, p.ID, r.Context())
	if err != nil {
		httpError(w, 409, err)
		return
	}
	defer done()
	if m, e := a.Message(v.ID); e == nil {
		if m.PeerID != p.ID || m.Direction != "in" || m.Kind != "file" || m.Name != v.Name || m.Size != v.Size {
			httpError(w, 409, errors.New("资源 ID 冲突"))
			return
		}
		if m.Status == "received" {
			jsonOut(w, 200, map[string]bool{"ok": true})
			return
		}
		a.finish(v.ID, "receiving", "", "")
	} else {
		if err = a.insertMessage(Message{ID: v.ID, PeerID: p.ID, Direction: "in", Kind: "file", Name: v.Name, Size: v.Size, MIME: v.MIME, Status: "receiving", Created: time.Now().UnixMilli()}); err != nil {
			httpError(w, 500, err)
			return
		}
	}
	success := false
	defer func() {
		if !success {
			detail := "连接中断，等待发送方重试"
			if err != nil {
				detail = friendlyError(err)
			}
			status := "failed"
			if ctx.Err() != nil {
				status = "cancelled"
				detail = "传输已取消或连接已关闭"
			}
			a.finish(v.ID, status, detail, "")
		}
	}()
	if err = checkSpace(a.Root, v.Size); err != nil {
		httpError(w, 507, err)
		return
	}
	tmp, err := os.CreateTemp(filepath.Join(a.Root, "tmp"), "receive-")
	if err != nil {
		httpError(w, 500, err)
		return
	}
	defer func() { tmp.Close(); os.Remove(tmp.Name()) }()
	// Cancel closes the network body so a blocked read unblocks immediately.
	stop := context.AfterFunc(ctx, func() { _ = http.NewResponseController(w).SetReadDeadline(time.Now()); r.Body.Close() })
	defer stop()
	n, err := copyContext(ctx, tmp, io.LimitReader(r.Body, v.Size+1), a.progressFunc(v.ID))
	if err != nil || n != v.Size {
		httpError(w, 400, errors.New("文件接收中断或长度不匹配"))
		return
	}
	if err = tmp.Sync(); err != nil {
		httpError(w, 500, err)
		return
	}
	if err = tmp.Close(); err != nil {
		httpError(w, 500, err)
		return
	}
	dir := filepath.Join(a.Root, "received", v.ID)
	if err = os.MkdirAll(dir, 0700); err != nil {
		httpError(w, 500, err)
		return
	}
	path := filepath.Join(dir, v.Name)
	if err = os.Rename(tmp.Name(), path); err != nil {
		httpError(w, 500, err)
		return
	}
	if err = a.finish(v.ID, "received", "", path); err != nil {
		httpError(w, 500, err)
		return
	}
	success = true
	a.notifyReceived(v.ID, p.ID)
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func copyContext(ctx context.Context, w io.Writer, r io.Reader, progress func(int64)) (int64, error) {
	buf := make([]byte, 128<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, e := r.Read(buf)
		if n > 0 {
			written, we := w.Write(buf[:n])
			total += int64(written)
			if progress != nil {
				progress(total)
			}
			if we != nil {
				return total, we
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		if e != nil {
			if e == io.EOF {
				return total, nil
			}
			return total, e
		}
	}
}
func (a *App) FilePath(id string) (string, error) {
	m, err := a.Message(id)
	if err != nil {
		return "", err
	}
	if m.Kind != "file" || m.Path == "" {
		return "", errors.New("文件尚不可用")
	}
	clean := filepath.Clean(m.Path)
	rel, err := filepath.Rel(a.Root, clean)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", errors.New("无效文件路径")
	}
	if _, err = os.Stat(clean); err != nil {
		return "", errors.New("文件已被移走或删除")
	}
	return clean, nil
}
func (a *App) SaveFile(id, destination string) error {
	path, err := a.FilePath(id)
	if err != nil {
		return err
	}
	if filepath.Clean(path) == filepath.Clean(destination) {
		return nil
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.CreateTemp(filepath.Dir(destination), ".localfly-save-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, src)
	if err == nil {
		err = out.Sync()
	}
	ce := out.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return os.Rename(out.Name(), destination)
}
