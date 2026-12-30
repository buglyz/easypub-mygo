package webui

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

// withSecurityHeaders 为所有响应附加安全头。
func (s *Server) withSecurityHeaders(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		next(w, r)
	}
}

// withHostCheck 拒绝 Host 头不在白名单内的请求（防 DNS rebinding）。
func (s *Server) withHostCheck(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.ToLower(strings.Trim(host, "[]"))
		if host == "" || s.allowedHosts[host] || net.ParseIP(host) != nil {
			next(w, r)
			return
		}
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "Host 不在允许列表内(防 DNS rebinding)。如需通过域名访问，请设置 EASYPUB_ALLOWED_HOSTS=你的域名",
		})
	}
}

// withAuth 令牌鉴权中间件。
// 主令牌来源优先级：X-Auth-Token 头 > Authorization: Bearer <token> > ?token= 查询参数。
// 下载端点额外接受服务端签发的短时单文件票据 ?ticket=<hex>，避免前端下载链接暴露主令牌。
func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Token == "" {
			next(w, r)
			return
		}
		if validToken(tokenFromRequest(r), s.cfg.Token) {
			next(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/download/") {
			name := strings.TrimPrefix(r.URL.Path, "/api/download/")
			if s.validDownloadTicket(r.URL.Query().Get("ticket"), name) {
				next(w, r)
				return
			}
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="easypub"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "缺少或无效的访问令牌"})
	}
}

// issueDownloadTicket 为指定生成文件签发短时下载票据（仅在启用令牌鉴权时返回非空）。
func (s *Server) issueDownloadTicket(fileName string) string {
	if s.cfg.Token == "" || fileName == "" {
		return ""
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	ticket := hex.EncodeToString(raw)
	now := time.Now()
	s.ticketMu.Lock()
	s.pruneExpiredTicketsLocked(now)
	s.tickets[ticket] = downloadTicket{
		fileName:  fileName,
		expiresAt: now.Add(downloadTicketTTL),
	}
	s.ticketMu.Unlock()
	return ticket
}

func (s *Server) validDownloadTicket(ticket, fileName string) bool {
	if ticket == "" || fileName == "" {
		return false
	}
	now := time.Now()
	s.ticketMu.Lock()
	defer s.ticketMu.Unlock()
	entry, ok := s.tickets[ticket]
	if !ok {
		return false
	}
	if !now.Before(entry.expiresAt) {
		delete(s.tickets, ticket)
		return false
	}
	return subtle.ConstantTimeCompare([]byte(entry.fileName), []byte(fileName)) == 1
}

func (s *Server) pruneExpiredTickets(now time.Time) {
	s.ticketMu.Lock()
	s.pruneExpiredTicketsLocked(now)
	s.ticketMu.Unlock()
}

func (s *Server) pruneExpiredTicketsLocked(now time.Time) {
	for k, v := range s.tickets {
		if !now.Before(v.expiresAt) {
			delete(s.tickets, k)
		}
	}
}

func tokenFromRequest(r *http.Request) string {
	if v := r.Header.Get("X-Auth-Token"); v != "" {
		return v
	}
	if v := r.Header.Get("Authorization"); v != "" {
		if len(v) > 7 && strings.EqualFold(v[:7], "Bearer ") {
			return strings.TrimSpace(v[7:])
		}
	}
	if v := r.URL.Query().Get("token"); v != "" {
		return v
	}
	return ""
}

func validToken(got, want string) bool {
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) withRequestLog(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next(rec, r)
		log.Printf("%s %s %s -> %d (%s)",
			sanitizeLogField(clientIP(r)),
			sanitizeLogField(r.Method),
			sanitizeLogField(r.URL.Path),
			rec.status,
			time.Since(start).Round(time.Millisecond),
		)
	}
}

func sanitizeLogField(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)
}

func clientIP(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		if i := strings.IndexByte(v, ','); i >= 0 {
			return strings.TrimSpace(v[:i])
		}
		return strings.TrimSpace(v)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
