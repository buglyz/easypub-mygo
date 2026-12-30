package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	winAbsPathRe  = regexp.MustCompile(`[A-Za-z]:\\[^\s"'<>|]*`)
	unixAbsPathRe = regexp.MustCompile(`/(?:etc|usr|var|home|root|tmp|opt|Users|data|srv|mnt|Volumes)(?:/[^\s"'<>|]*)*`)
)

// isWindowsReservedName 判断文件名主干是否为 Windows 保留设备名。
func isWindowsReservedName(stem string) bool {
	base := strings.ToUpper(strings.TrimSpace(stem))
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

// displayNameFromUpload 由上传文件名生成下载展示名（主名 + 目标扩展名）。
func displayNameFromUpload(uploadName, wantExt string) string {
	base := filepath.Base(strings.ReplaceAll(uploadName, "\\", "/"))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	stem = sanitizeFileStem(stem)
	if stem == "" {
		stem = "book"
	}
	wantExt = strings.ToLower(wantExt)
	if wantExt != ".epub" && wantExt != ".mobi" {
		wantExt = ".epub"
	}
	return stem + wantExt
}

// sanitizeFileStem 去掉路径分隔、Windows 非法字符与保留设备名，保留可读主名。
func sanitizeFileStem(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r < 32 || r == 127:
			continue
		case strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteByte('_')
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	out = strings.Trim(out, ". ")
	const maxRunes = 120
	if rs := []rune(out); len(rs) > maxRunes {
		out = string(rs[:maxRunes])
		out = strings.TrimRight(out, ". ")
	}
	if out == "." || out == ".." {
		return ""
	}
	if out != "" && isWindowsReservedName(out) {
		out = "_" + out
	}
	return out
}

func sanitizeDownloadName(raw, wantExt string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	base := filepath.Base(strings.ReplaceAll(raw, "\\", "/"))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	stem = sanitizeFileStem(stem)
	if stem == "" {
		return ""
	}
	wantExt = strings.ToLower(wantExt)
	if wantExt != ".epub" && wantExt != ".mobi" {
		return ""
	}
	return stem + wantExt
}

func contentDispositionAttachment(name string) string {
	var ascii strings.Builder
	for _, r := range name {
		if r < 128 && r >= 32 && r != '"' && r != '\\' {
			ascii.WriteByte(byte(r))
		} else {
			ascii.WriteByte('_')
		}
	}
	fallback := ascii.String()
	if fallback == "" || fallback == "." || fallback == ".." {
		fallback = "download"
	}
	encoded := url.PathEscape(name)
	encoded = strings.ReplaceAll(encoded, "+", "%20")
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, fallback, encoded)
}

// safeErr 精准脱敏系统路径与 os.PathError，避免把正常文案中的 "/"（如 UTF-8/GBK）误伤为「请求无效」。
func safeErr(err error) string {
	if err == nil {
		return "未知错误"
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return "文件处理失败"
	}
	msg := truncateRunes(err.Error(), 200)
	if winAbsPathRe.MatchString(msg) || unixAbsPathRe.MatchString(msg) {
		if strings.Contains(msg, "解析上传") {
			return "上传失败或文件过大"
		}
		if strings.Contains(msg, "编码") {
			return "编码识别失败"
		}
		if strings.Contains(msg, "文件") {
			return "文件处理失败"
		}
		return "请求无效"
	}
	return msg
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	n := 0
	for i := range s {
		if n == max {
			return s[:i]
		}
		n++
	}
	return s
}

func clampInt(v, min, max, def int) int {
	if v == 0 && def != 0 && min > 0 {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func clampFloat(v, min, max, def float64) float64 {
	if v < min {
		if v == 0 && def != 0 {
			return def
		}
		return min
	}
	if v > max {
		return max
	}
	return v
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func contentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "application/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	}
	return "application/octet-stream"
}

func safeJoin(base, p string) bool {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
