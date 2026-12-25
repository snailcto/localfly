package core

import (
	"crypto/subtle"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"localfly/internal/i18n"
)

// LocalHandler exposes the UI only to a loopback listener. A launch-specific
// secret bootstraps an HttpOnly session; same-origin checks protect every write.
func (a *App) LocalHandler(assets fs.FS) (http.Handler, string) {
	key := randomID() + randomID()
	cookieName := "localfly_session_" + a.ID[:12]
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/locale", func(w http.ResponseWriter, r *http.Request) {
		language := i18n.Resolve(a.Preferences().Language, i18n.SystemLanguage())
		jsonOut(w, 200, map[string]any{"language": language, "messages": i18n.Catalog(language)})
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, a.State()) })
	mux.HandleFunc("GET /api/preferences", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, a.Preferences()) })
	mux.HandleFunc("POST /api/preferences", func(w http.ResponseWriter, r *http.Request) {
		var input PreferencePatch
		if err := decodeJSON(w, r, &input); err != nil {
			httpError(w, 400, err)
			return
		}
		if err := a.UpdatePreferences(input); err != nil {
			httpError(w, 400, err)
			return
		}
		jsonOut(w, 200, a.Preferences())
	})
	mux.HandleFunc("GET /api/messages", func(w http.ResponseWriter, r *http.Request) {
		messages, err := a.Messages(r.URL.Query().Get("peer"), r.URL.Query().Get("before"))
		if err != nil {
			httpError(w, 400, err)
			return
		}
		jsonOut(w, 200, messages)
	})
	mux.HandleFunc("GET /api/message/{id}", func(w http.ResponseWriter, r *http.Request) {
		m, e := a.Message(r.PathValue("id"))
		if e != nil {
			httpError(w, 404, e)
			return
		}
		jsonOut(w, 200, m)
	})
	action := func(fn func(*http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			v, err := fn(r)
			if err != nil {
				httpError(w, 400, err)
				return
			}
			if v == nil {
				v = map[string]bool{"ok": true}
			}
			jsonOut(w, 200, v)
		}
	}
	type input struct {
		ID      string `json:"id"`
		Peer    string `json:"peer"`
		Address string `json:"address"`
		Text    string `json:"text"`
		Accept  bool   `json:"accept"`
	}
	read := func(r *http.Request) (input, error) { var v input; err := decodeJSON(nil, r, &v); return v, err }
	mux.HandleFunc("POST /api/probe", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return a.Probe(v.Address)
	}))
	mux.HandleFunc("POST /api/discover", action(func(r *http.Request) (any, error) {
		return nil, a.RequestDiscovery()
	}))
	mux.HandleFunc("POST /api/device", action(func(r *http.Request) (any, error) {
		var input struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(nil, r, &input); err != nil {
			return nil, err
		}
		if err := a.Rename(input.Name); err != nil {
			return nil, err
		}
		return map[string]string{"name": a.DeviceName()}, nil
	}))
	mux.HandleFunc("POST /api/pair", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return a.RequestPair(v.ID)
	}))
	mux.HandleFunc("POST /api/respond", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return nil, a.RespondPair(v.ID, v.Accept)
	}))
	mux.HandleFunc("POST /api/disconnect", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return nil, a.Disconnect(v.ID)
	}))
	mux.HandleFunc("POST /api/active", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return nil, a.SetActive(v.ID)
	}))
	mux.HandleFunc("POST /api/text", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return a.SendText(v.Peer, v.Text)
	}))
	mux.HandleFunc("POST /api/retry", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return nil, a.Retry(v.ID)
	}))
	mux.HandleFunc("POST /api/cancel", action(func(r *http.Request) (any, error) {
		v, e := read(r)
		if e != nil {
			return nil, e
		}
		return nil, a.Cancel(v.ID)
	}))
	mux.HandleFunc("POST /api/upload", action(func(r *http.Request) (any, error) {
		return a.Upload(r.URL.Query().Get("peer"), r.URL.Query().Get("name"), r.ContentLength, r.Body)
	}))
	mux.HandleFunc("GET /api/file/{id}", func(w http.ResponseWriter, r *http.Request) {
		path, err := a.FilePath(r.PathValue("id"))
		if err != nil {
			httpError(w, 404, err)
			return
		}
		contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
		if r.URL.Query().Get("preview") == "1" {
			switch contentType {
			case "image/png", "image/jpeg", "image/gif", "image/webp":
				w.Header().Set("Content-Type", contentType)
			default:
				httpError(w, 400, errors.New("此格式不支持内嵌预览"))
				return
			}
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(path)}))
		}
		http.ServeFile(w, r, path)
	})
	mux.Handle("GET /", http.FileServer(http.FS(assets)))
	return a.trackHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.URL.Path == "/" && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("key")), []byte(key)) == 1 {
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		cookie, e := r.Cookie(cookieName)
		if e != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(key)) != 1 {
			httpError(w, 401, errors.New("请从 LocalFly 桌面应用打开界面"))
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if r.Header.Get("Origin") != "http://"+r.Host {
				httpError(w, 403, errors.New("请求来源无效"))
				return
			}
		}
		mux.ServeHTTP(w, r)
	})), key
}
