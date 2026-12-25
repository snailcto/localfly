package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"time"
)

// QuickSendInput is submitted only after the native preview is confirmed.
// The destination is explicit and never read from the changing active tab.
type QuickSendInput struct {
	RequestID string   `json:"requestId"`
	PeerID    string   `json:"peerId"`
	Kind      string   `json:"kind"`
	Text      string   `json:"text"`
	Paths     []string `json:"paths"`
	Image     string   `json:"image"`
}

type quickSubmission struct {
	Signature    string
	IDs          []string
	Created      int64
	PartialError string
}

// ConfirmQuick binds retries to the same resource IDs. A second click or a retry
// after a lost acknowledgement cannot create another copy on the receiver.
func (a *App) ConfirmQuick(input QuickSendInput) ([]string, error) {
	if input.RequestID == "" || len(input.RequestID) > 80 {
		return nil, errors.New("发送确认已失效，请重新放入内容")
	}
	imageDigest := sha256.Sum256([]byte(input.Image))
	signatureData, _ := json.Marshal(struct {
		Peer, Kind, Text string
		Paths            []string
		Image            [32]byte
	}{input.PeerID, input.Kind, input.Text, input.Paths, imageDigest})
	signature := fingerprint(signatureData)
	a.quickMu.Lock()
	defer a.quickMu.Unlock()
	if _, err := a.target(input.PeerID); err != nil {
		return nil, err
	}
	if old, ok := a.quickSubmissions[input.RequestID]; ok {
		if old.Signature != signature {
			return nil, errors.New("预览内容或接收设备已改变，请重新确认")
		}
		for _, id := range old.IDs {
			m, err := a.Message(id)
			if err != nil {
				return old.IDs, err
			}
			if m.Status == "failed" || m.Status == "cancelled" {
				if err = a.Retry(id); err != nil {
					return old.IDs, err
				}
			}
		}
		if old.PartialError != "" {
			return old.IDs, errors.New(old.PartialError)
		}
		return old.IDs, nil
	}
	ids, err := a.SendQuick(input)
	if len(ids) > 0 {
		if a.quickSubmissions == nil {
			a.quickSubmissions = map[string]quickSubmission{}
		}
		if len(a.quickSubmissions) >= 128 {
			oldest := ""
			var created int64 = 1<<63 - 1
			for id, item := range a.quickSubmissions {
				if item.Created < created {
					oldest = id
					created = item.Created
				}
			}
			delete(a.quickSubmissions, oldest)
		}
		partial := ""
		if err != nil {
			partial = fmt.Sprintf("已有 %d 个文件加入队列，其余请重新放入：%v", len(ids), err)
		}
		a.quickSubmissions[input.RequestID] = quickSubmission{signature, ids, time.Now().UnixMilli(), partial}
		if partial != "" {
			return ids, errors.New(partial)
		}
	}
	return ids, err
}

// WaitQuick watches the durable transfer records, including files that were
// queued behind other work. Failed batches can then retry only failed IDs.
func (a *App) WaitQuick(ids []string) error {
	if len(ids) == 0 || len(ids) > 200 {
		return errors.New("发送队列为空或资源数量无效")
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	query := "SELECT status,error FROM messages WHERE id IN (" + strings.TrimRight(strings.Repeat("?,", len(ids)), ",") + ")"
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := a.ctx.Err(); err != nil {
			return err
		}
		rows, err := a.db.Query(query, args...)
		if err != nil {
			return err
		}
		count, failed, active := 0, 0, false
		detail := ""
		for rows.Next() {
			var status, reason string
			if err = rows.Scan(&status, &reason); err != nil {
				rows.Close()
				return err
			}
			count++
			switch status {
			case "queued", "sending":
				active = true
			case "sent":
			default:
				failed++
				if detail == "" {
					detail = reason
					if detail == "" {
						detail = "传输未完成"
					}
				}
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if count != len(ids) {
			return errors.New("部分传输记录缺失，请重新放入资源")
		}
		if !active {
			if failed > 0 {
				return fmt.Errorf("%d 个资源未送达：%s。可以重试，已送达内容不会重复发送。", failed, detail)
			}
			return nil
		}
		select {
		case <-a.ctx.Done():
			return a.ctx.Err()
		case <-ticker.C:
		}
	}
}

func (a *App) SendQuick(input QuickSendInput) ([]string, error) {
	if _, err := a.target(input.PeerID); err != nil {
		return nil, err
	}
	switch input.Kind {
	case "text":
		id, err := a.SendText(input.PeerID, input.Text)
		if err != nil {
			return nil, err
		}
		return []string{id}, nil
	case "files":
		return a.SendPaths(input.PeerID, input.Paths)
	case "image":
		const maxImage = 64 << 20
		if len(input.Image) > base64.StdEncoding.EncodedLen(maxImage) {
			return nil, errors.New("粘贴图片超过 64 MB，请保存为文件后发送")
		}
		data, err := base64.StdEncoding.DecodeString(input.Image)
		if err != nil {
			return nil, errors.New("无法读取粘贴图片，请重新复制")
		}
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width < 1 || config.Height < 1 {
			return nil, errors.New("粘贴内容不是有效的 PNG 图片")
		}
		id, err := a.Upload(input.PeerID, "粘贴图片-"+time.Now().Format("20060102-150405.000")+".png", int64(len(data)), bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return []string{id}, nil
	default:
		return nil, errors.New("不支持此粘贴内容，请使用文字、图片或普通文件")
	}
}
