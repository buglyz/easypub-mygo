package webui

import (
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/buglyz/easypub-mygo/internal/converter"
	"github.com/buglyz/easypub-mygo/internal/txt"
)

// handleIndex 提供内嵌前端页面与静态资源。
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		b, err := fs.ReadFile(staticFS, "static/index.html")
		if err != nil {
			http.Error(w, "前端页面缺失", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	b, err := fs.ReadFile(staticFS, "static/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType(name))
	w.Write(b)
}

// detectReq 是 /api/detect 的请求体。
// 不接受客户端 ConfigPath，避免任意本地文件读取。
type detectReq struct {
	Title       string `json:"title"`
	Author      string `json:"author"`
	SplitMode   int    `json:"splitMode"`
	SplitCount  int    `json:"splitCount"`
	FullReg     string `json:"fullReg"`
	AutoMark    bool   `json:"autoMark"`
	RemoveBlank bool   `json:"removeBlank"`
	AddSpace    bool   `json:"addSpace"`
	AddSpaceCnt int    `json:"addSpaceCount"`
	Encoding    string `json:"encoding"`
}

func (s *Server) handleAuthCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{
		"ok":           true,
		"authRequired": s.cfg.Token != "",
	})
}

func detectHandler(req *detectReq, text, encoding string) (map[string]interface{}, error) {
	opt := buildTxtOverrides(req)
	chapters, err := txt.Parse(text, opt)
	if err != nil {
		return nil, fmt.Errorf("解析失败: %w", err)
	}
	titles := make([]string, 0, len(chapters))
	for _, c := range chapters {
		t := strings.TrimSpace(c.Title)
		if t == "" {
			continue
		}
		titles = append(titles, t)
	}
	count := len(titles)
	if opt.SplitMode == 2 && count == 0 {
		count = len(chapters)
	}
	if encoding == "" {
		encoding = "UTF-8"
	}
	res := map[string]interface{}{
		"count":    count,
		"titles":   titles,
		"encoding": encoding,
	}
	if sampleTitle, sampleParas := extractDetectSample(chapters); len(sampleParas) > 0 {
		res["sample"] = map[string]interface{}{
			"title":      sampleTitle,
			"paragraphs": sampleParas,
		}
	}
	return res, nil
}

func extractDetectSample(chapters []txt.Chapter) (string, []string) {
	const maxParas = 4
	const maxParaRunes = 280
	collect := func(c txt.Chapter) []string {
		paras := make([]string, 0, maxParas)
		for _, raw := range c.Body {
			p := strings.TrimSpace(html.UnescapeString(raw))
			if p == "" {
				continue
			}
			paras = append(paras, truncateRunes(p, maxParaRunes))
			if len(paras) >= maxParas {
				break
			}
		}
		return paras
	}
	for _, c := range chapters {
		if strings.TrimSpace(c.Title) == "" {
			continue
		}
		if paras := collect(c); len(paras) > 0 {
			return strings.TrimSpace(c.Title), paras
		}
	}
	for _, c := range chapters {
		if paras := collect(c); len(paras) > 0 {
			title := strings.TrimSpace(c.Title)
			if title == "" {
				title = "首章正文"
			}
			return title, paras
		}
	}
	return "", nil
}

func buildTxtOverrides(req *detectReq) txt.Options {
	splitMode := req.SplitMode
	if splitMode < 0 || splitMode > 2 {
		splitMode = 0
	}
	fullReg := truncateRunes(req.FullReg, 200)
	opt := txt.Options{
		AutoMark:          req.AutoMark,
		RemoveBlankLine:   req.RemoveBlank,
		SplitMode:         splitMode,
		SplitCount:        req.SplitCount,
		FullReg:           fullReg,
		AddSpace:          req.AddSpace,
		AddSpaceCount:     req.AddSpaceCnt,
		ForceEmptyChapter: true,
	}
	if opt.FullReg == "" && opt.SplitMode == 0 {
		opt.AutoMark = true
	}
	if opt.AddSpace && opt.AddSpaceCount <= 0 {
		opt.AddSpaceCount = 1
	}
	return opt
}

func (s *Server) handleDetect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	req, text, encoding, lossy, err := parseUpload(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": safeErr(err)})
		return
	}
	res, err := detectHandler(req, text, encoding)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": safeErr(err)})
		return
	}
	if lossy {
		res["lossy"] = true
	}
	writeJSON(w, http.StatusOK, res)
}

type convertReq struct {
	LineHeight   int
	FontSize     int
	MarginTop    int
	MarginTopSet bool
	TextAlign    int
	Indent       float64
	EnableMobi   bool
}

func (s *Server) handleConvert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	req, text, encoding, fileName, lossy, err := parseUploadWithName(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": safeErr(err)})
		return
	}
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	default:
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "服务器忙，请稍后重试"})
		return
	}
	marginRaw := strings.TrimSpace(r.FormValue("marginTop"))
	creq := &convertReq{
		LineHeight:   clampInt(atoi(r.FormValue("lineHeight")), 50, 300, 120),
		FontSize:     clampInt(atoi(r.FormValue("fontSize")), 50, 300, 100),
		MarginTop:    clampInt(atoi(marginRaw), 0, 50, 5),
		MarginTopSet: marginRaw != "",
		TextAlign:    clampInt(atoi(r.FormValue("textAlign")), 0, 3, 0),
		Indent:       clampFloat(atof(r.FormValue("indent")), 0, 4, 0),
		EnableMobi:   parseBool(r.FormValue("enableMobi")),
	}

	base := time.Now().Format("20060102-150405") + "-" + randSuffix()
	outPath := filepath.Join(s.outputs, base+".epub")
	cfgPath := ""
	if p := filepath.Join(s.cfg.WorkDir, "config.xml"); fileExists(p) {
		cfgPath = p
	}
	txtOpt := buildTxtOverrides(req)
	co := converter.Options{
		Input:          fileName,
		Output:         outPath,
		Title:          req.Title,
		Author:         req.Author,
		BaseDir:        s.cfg.WorkDir,
		ConfigPath:     cfgPath,
		EnableMobi:     creq.EnableMobi,
		TXTOverrides:   &txtOpt,
		TXTOverrideAll: true,
		CSSOverrides: &converter.CSSOverrides{
			LineHeight:   creq.LineHeight,
			FontSize:     creq.FontSize,
			MarginTop:    creq.MarginTop,
			MarginTopSet: creq.MarginTopSet,
			TextAlign:    creq.TextAlign,
			Indent:       creq.Indent,
		},
	}

	res, err := converter.ConvertText(r.Context(), co, text, encoding)
	partial := false
	warning := ""
	if err != nil {
		// MOBI 阶段失败但 EPUB 已落盘时保留产物并返回部分成功，避免丢失 EPUB。
		if res != nil && res.EpubPath != "" {
			cause := err
			if u := errors.Unwrap(err); u != nil {
				cause = u
			}
			partial = true
			warning = "EPUB 已生成，MOBI 失败: " + safeErr(cause)
			if res.Warning != "" {
				warning += "；" + res.Warning
			}
			log.Printf("convert partial (MOBI failed): %v", err)
		} else {
			var inErr *converter.InputError
			if errors.As(err, &inErr) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": safeErr(inErr)})
				return
			}
			log.Printf("convert error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "转换失败"})
			return
		}
	} else {
		warning = res.Warning
	}

	dlName := filepath.Base(res.EpubPath)
	epubDisplay := displayNameFromUpload(fileName, ".epub")
	epubDownload := s.buildDownloadURL(dlName, epubDisplay)
	mobiName := ""
	mobiDisplay := ""
	mobiDownload := ""
	if res.MobiPath != "" {
		mobiName = filepath.Base(res.MobiPath)
		mobiDisplay = displayNameFromUpload(fileName, ".mobi")
		mobiDownload = s.buildDownloadURL(mobiName, mobiDisplay)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"download":     epubDownload,
		"epub":         dlName,
		"epubName":     epubDisplay,
		"mobi":         mobiName,
		"mobiName":     mobiDisplay,
		"mobiDownload": mobiDownload,
		"chapters":     res.ChapterCount,
		"encoding":     res.Encoding,
		"lossy":        lossy || res.LossyDecode,
		"partial":      partial,
		"warning":      warning,
	})
}

func (s *Server) buildDownloadURL(fileName, displayName string) string {
	q := url.Values{}
	q.Set("name", displayName)
	if ticket := s.issueDownloadTicket(fileName); ticket != "" {
		q.Set("ticket", ticket)
	}
	return "/api/download/" + fileName + "?" + q.Encode()
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/download/")
	if name == "" || !downloadNameRe.MatchString(name) {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	full := filepath.Join(s.outputs, name)
	if !safeJoin(s.outputs, full) {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	if !fileExists(full) {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	ct := "application/octet-stream"
	if ext == ".epub" {
		ct = "application/epub+zip"
	} else if ext == ".mobi" {
		ct = "application/x-mobipocket-ebook"
	}
	display := sanitizeDownloadName(r.URL.Query().Get("name"), ext)
	if display == "" {
		display = name
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", contentDispositionAttachment(display))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, full)
}
