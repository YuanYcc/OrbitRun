// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	n "github.com/onllm-dev/onwatch/v2/internal/dispatchnotify"
	"html/template"
	"io"
	"net/http"
)

// Reuse NativeDispatch's authenticated desktop-only, loopback, same-origin
// transport and existing private sidecar instead of opening another DB path.
type noticeRouteKey struct{}

func (h *Handler) DispatchNotices(w http.ResponseWriter, r *http.Request) {
	h.NativeDispatch(w, r.WithContext(context.WithValue(r.Context(), noticeRouteKey{}, true)))
}

var noticesAssets = func() map[string]string {
	out := map[string]string{}
	for _, name := range []string{"dispatch-notices.js", "dispatch-notices.css"} {
		b, e := staticFS.ReadFile("static/" + name)
		if e != nil {
			panic(e)
		}
		out[name] = fmt.Sprintf("%x", sha256.Sum256(b))[:16]
	}
	return out
}()
var noticePage = template.Must(template.New("noticeCenter").Funcs(template.FuncMap{"dispatchVersion": dispatchVersion, "noticeVersion": func(n string) string { return noticesAssets[n] }}).ParseFS(templatesFS, "templates/dispatch-notices.html"))

func (h *Handler) NotificationCenterPage(w http.ResponseWriter, r *http.Request) {
	if !h.nativeDispatchLocal(r) {
		http.NotFound(w, r)
		return
	}
	if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
	data := map[string]any{"BasePath": h.getBasePath(), "DesktopLanguage": h.desktopLanguage()}
	h.firstPaint(data, r, "ko")
	if e := noticePage.ExecuteTemplate(w, "dispatch-notices.html", data); e != nil {
		http.Error(w, "could not render", 500)
	}
}

type noticeRequest struct {
	Action  string
	ID      string
	Version int64
	Prefs   n.Preferences
}

func readNoticeRequest(w http.ResponseWriter, r *http.Request, out *noticeRequest) bool {
	b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if e != nil || !dispatchadapter.UnambiguousObject(b, 2048) {
		return false
	}
	var head struct{ Action string }
	if json.Unmarshal(b, &head) != nil {
		return false
	}
	out.Action = head.Action
	decode := func(v any) bool {
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		return d.Decode(v) == nil
	}
	switch head.Action {
	case "ack":
		var v struct {
			Action, ID string
			Version    int64
		}
		if !decode(&v) {
			return false
		}
		out.ID = v.ID
		out.Version = v.Version
	case "highlights":
		return decode(&head)
	case "preferences":
		var v struct {
			Action                             string
			Version                            *int64
			Highlights                         *bool
			Minimum                            *n.Severity
			TimeZone                           *string
			Quiet                              *bool
			StartMinute, EndMinute, MaxPerHour *int
		}
		if !decode(&v) || v.Version == nil || v.Highlights == nil || v.Minimum == nil || v.TimeZone == nil || v.Quiet == nil || v.StartMinute == nil || v.EndMinute == nil || v.MaxPerHour == nil {
			return false
		}
		out.Prefs = n.Preferences{Version: *v.Version, Highlights: *v.Highlights, Minimum: *v.Minimum, TimeZone: *v.TimeZone, Quiet: *v.Quiet, StartMinute: *v.StartMinute, EndMinute: *v.EndMinute, MaxPerHour: *v.MaxPerHour}
	default:
		return false
	}
	return true
}
func serveNotices(w http.ResponseWriter, r *http.Request, s *dispatchapp.Service, in noticeRequest) {
	ctx := r.Context()
	c, e := s.Notifications(ctx)
	if e != nil {
		respondError(w, 503, "notice_store_unavailable")
		return
	}
	sync, e := c.SyncDispatch(ctx, 256)
	if e != nil {
		respondError(w, 503, "notice_store_unavailable")
		return
	}
	// Read-only with respect to the reviewer: this opens no provider/host, does
	// not inspect raw reports and never replays an execution, even on 409/restart.
	reviews, e := c.SyncReviews(ctx, 16)
	if e != nil {
		respondError(w, 503, "notice_projection_unavailable")
		return
	}
	sync.More = sync.More || reviews.More
	var out any
	if r.Method == "GET" {
		var p n.Page
		var pref n.Preferences
		p, e = c.List(ctx, 80, r.URL.Query().Get("unread") == "1")
		if e == nil {
			pref, e = c.Preferences(ctx)
		}
		out = map[string]any{"inbox": p, "preferences": pref, "sync": sync, "reviewSync": reviews}
	} else {
		switch in.Action {
		case "ack":
			e = c.Ack(ctx, in.ID, in.Version)
			out = map[string]bool{"acknowledged": e == nil}
		case "highlights":
			out, e = c.ClaimHighlights(ctx, 5)
		case "preferences":
			out, e = c.SetPreferences(ctx, in.Prefs)
		default:
			e = n.ErrInput
		}
	}
	if e != nil {
		code, key := 503, "notice_store_unavailable"
		if errors.Is(e, n.ErrInput) {
			code, key = 400, "invalid_notice_input"
		} else if errors.Is(e, n.ErrChanged) {
			code, key = 409, "notice_changed_reload"
		}
		respondError(w, code, key)
		return
	}
	respondJSON(w, 200, out)
}
