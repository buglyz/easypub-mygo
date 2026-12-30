// Package webui 提供基于标准库 net/http 的本地 Web 界面，
// 复用 internal/converter 完成 TXT→EPUB 转换。
package webui

import (
	"context"
	"embed"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed static/*
var staticFS embed.FS

// maxUploadBytes 是上传文件的硬上限(32MB)。
const maxUploadBytes = 32 << 20

// maxConcurrentConverts 限制同时进行的转换数，避免大文件并发 OOM。
const maxConcurrentConverts = 2

// outputRetention 是生成产物的最长保留时间，超过即由后台清理删除。
const outputRetention = 24 * time.Hour

// cleanupInterval 是后台清理的扫描周期。
const cleanupInterval = 1 * time.Hour

// shutdownTimeout 是收到 SIGTERM 后等待在途请求的最长时间。
const shutdownTimeout = 20 * time.Second

// downloadTicketTTL 是单文件下载票据的有效期，避免在下载链接中暴露主令牌。
const downloadTicketTTL = 10 * time.Minute

// downloadNameRe 限制下载文件名格式，与 outPath 命名一致。
var downloadNameRe = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{8}\.(epub|mobi)$`)

// Config 描述服务配置。
type Config struct {
	Addr    string // 监听地址,如 "127.0.0.1:8080"
	WorkDir string // 工作目录,用于查找 config.xml/ereaders.xml,也是默认输出目录
	Version string
	// Token 访问令牌；非空时所有业务端点(除 /healthz)要求鉴权。
	// 前端下载链接自动改用短时单文件票据 ?ticket=...，避免暴露主令牌。
	Token string
	// AllowedHosts 额外的允许 Host 列表(如反向代理后的域名)。
	// 也支持环境变量 EASYPUB_ALLOWED_HOSTS(逗号分隔)。
	AllowedHosts []string
}

type downloadTicket struct {
	fileName  string
	expiresAt time.Time
}

// Server 是 WebUI 服务。
type Server struct {
	cfg          Config
	outputs      string
	sem          chan struct{}
	allowedHosts map[string]bool

	ticketMu sync.Mutex
	tickets  map[string]downloadTicket
}

// New 构造 Server。静默创建输出目录。
func New(cfg Config) (*Server, error) {
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:8080"
	}
	if cfg.WorkDir == "" {
		if cwd, err := os.Getwd(); err == nil {
			cfg.WorkDir = cwd
		}
	}
	outputs := filepath.Join(cfg.WorkDir, ".easypub-output")
	if err := os.MkdirAll(outputs, 0o755); err != nil {
		return nil, fmt.Errorf("创建输出目录失败: %w", err)
	}
	return &Server{
		cfg:          cfg,
		outputs:      outputs,
		sem:          make(chan struct{}, maxConcurrentConverts),
		allowedHosts: buildAllowedHosts(cfg),
		tickets:      make(map[string]downloadTicket),
	}, nil
}

// buildAllowedHosts 汇总 Host 白名单：监听地址的 host + 本机别名 + 显式配置 + 环境变量。
func buildAllowedHosts(cfg Config) map[string]bool {
	out := map[string]bool{
		"localhost": true,
		"127.0.0.1": true,
		"::1":       true,
	}
	add := func(raw string) {
		h := strings.ToLower(strings.TrimSpace(raw))
		if h == "" {
			return
		}
		if host, _, err := net.SplitHostPort(h); err == nil {
			h = host
		}
		h = strings.Trim(h, "[]")
		if h != "" {
			out[h] = true
		}
	}
	add(cfg.Addr)
	for _, h := range cfg.AllowedHosts {
		add(h)
	}
	for _, h := range strings.Split(os.Getenv("EASYPUB_ALLOWED_HOSTS"), ",") {
		add(h)
	}
	return out
}

// Handler 构建包含完整路由与中间件链的 HTTP Handler，供 Run 与单元测试共用。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	public := func(h http.HandlerFunc) http.HandlerFunc {
		return s.withHostCheck(s.withRequestLog(s.withSecurityHeaders(h)))
	}
	protected := func(h http.HandlerFunc) http.HandlerFunc {
		return s.withHostCheck(s.withRequestLog(s.withSecurityHeaders(s.withAuth(h))))
	}
	mux.HandleFunc("/", public(s.handleIndex))
	mux.HandleFunc("/api/auth", protected(s.handleAuthCheck))
	mux.HandleFunc("/api/detect", protected(s.handleDetect))
	mux.HandleFunc("/api/convert", protected(s.handleConvert))
	mux.HandleFunc("/api/download/", protected(s.handleDownload))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

// Run 启动 HTTP 服务并阻塞，直至收到 SIGINT/SIGTERM 或发生致命错误。
func (s *Server) Run() error {
	mux := s.Handler()

	log.Printf("EasyPub WebUI 已启动: http://%s", s.cfg.Addr)
	if s.cfg.Version != "" {
		log.Printf("版本: %s", s.cfg.Version)
	}
	log.Printf("输出目录: %s", s.outputs)
	log.Printf("产物保留 %s，每 %s 清理一次", outputRetention, cleanupInterval)
	if s.cfg.Token != "" {
		log.Printf("已启用令牌鉴权(所有 /api/* 端点；下载链接使用短时单文件票据)")
	} else {
		log.Printf("警告: 未设置访问令牌,服务无鉴权; 公网部署请加 -token 或反向代理鉴权")
	}
	log.Printf("提示: 默认仅本机可访问；若需局域网访问请显式指定 -addr 0.0.0.0:8080 并注意无鉴权风险")
	srv := &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      320 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	cleanupCtx, cleanupCancel := context.WithCancel(context.Background())
	defer cleanupCancel()
	go s.cleanupLoop(cleanupCtx)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case sig := <-sigCh:
		log.Printf("收到信号 %s，开始优雅关闭（最长等待 %s）", sig, shutdownTimeout)
		cleanupCancel()
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return fmt.Errorf("优雅关闭失败: %w", err)
		}
		log.Printf("已关闭")
		return nil
	}
}

func (s *Server) cleanupLoop(ctx context.Context) {
	s.cleanupOnce()
	t := time.NewTicker(cleanupInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.cleanupOnce()
		}
	}
}

func (s *Server) cleanupOnce() {
	entries, err := os.ReadDir(s.outputs)
	if err == nil {
		cutoff := time.Now().Add(-outputRetention)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			if info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(s.outputs, e.Name()))
			}
		}
	}
	s.pruneExpiredTickets(time.Now())
}
