package webui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/buglyz/easypub-mygo/internal/util"
)

// maxMultipartMemory 是 multipart 解析的内存阈值(8MB)；超过部分暂存临时文件并在返回时清理。
const maxMultipartMemory = 8 << 20

// parseUpload 解析 multipart 上传，返回 detectReq、解码后的文本与探测到的原始编码。
// 忽略客户端 configPath 字段(防任意文件读取)。
func parseUpload(r *http.Request) (*detectReq, string, string, bool, error) {
	req, text, encoding, _, lossy, err := parseUploadWithName(r)
	return req, text, encoding, lossy, err
}

// parseUploadWithName 同 parseUpload，额外返回净化后的原始文件名(仅 base name)与是否有损解码。
// encoding 表单字段非空时按用户指定编码解码（自动探测误判时的人工兜底）。
func parseUploadWithName(r *http.Request) (*detectReq, string, string, string, bool, error) {
	// 硬限制 body 大小，防止超大上传撑爆内存。
	r.Body = http.MaxBytesReader(nil, r.Body, maxUploadBytes+1<<20) // 表单开销余量
	if err := r.ParseMultipartForm(maxMultipartMemory); err != nil {
		return nil, "", "", "", false, fmt.Errorf("解析上传失败: 文件过大或格式错误")
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	// 显式忽略 configPath，即使客户端发送也不读取。
	_ = r.FormValue("configPath")
	forcedEnc := normalizeEncoding(r.FormValue("encoding"))
	req := &detectReq{
		Title:       r.FormValue("title"),
		Author:      r.FormValue("author"),
		SplitMode:   atoi(r.FormValue("splitMode")),
		SplitCount:  atoi(r.FormValue("splitCount")),
		FullReg:     r.FormValue("fullReg"),
		AutoMark:    r.FormValue("autoMark") == "true" || r.FormValue("autoMark") == "1",
		RemoveBlank: r.FormValue("removeBlank") == "true" || r.FormValue("removeBlank") == "1",
		AddSpace:    r.FormValue("addSpace") == "true" || r.FormValue("addSpace") == "1",
		AddSpaceCnt: atoi(r.FormValue("addSpaceCount")),
		Encoding:    forcedEnc,
	}

	file, hdr, err := r.FormFile("file")
	if err != nil {
		return nil, "", "", "", false, fmt.Errorf("缺少文件字段")
	}
	defer file.Close()
	name := "upload.txt"
	if hdr != nil && hdr.Filename != "" {
		// 先统一反斜杠，确保 Linux 服务端收到 Windows 路径时也能彻底剥离目录成分。
		name = path.Base(strings.ReplaceAll(hdr.Filename, "\\", "/"))
		if name == "." || name == ".." || name == "" || name == "/" {
			name = "upload.txt"
		}
	}
	// 再限一次实际文件读取上限。
	limited := io.LimitReader(file, maxUploadBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", "", "", false, fmt.Errorf("读取文件失败")
	}
	if int64(len(data)) > maxUploadBytes {
		return nil, "", "", "", false, fmt.Errorf("文件超过 %d MB 限制", maxUploadBytes>>20)
	}
	if forcedEnc != "" {
		text, derr := util.DecodeAs(data, forcedEnc)
		if derr != nil {
			return nil, "", "", "", false, fmt.Errorf("按指定编码 %s 解码失败", forcedEnc)
		}
		return req, text, forcedEnc, name, false, nil
	}
	text, encoding, lossy, err := util.DetectAndDecodeTolerant(data)
	if err != nil {
		return nil, "", "", "", false, fmt.Errorf("编码识别失败")
	}
	return req, text, encoding, name, lossy, nil
}

// normalizeEncoding 把表单里的编码名规范成白名单内的标准写法；空值或 "auto" 返回空。
// 白名单之外一律忽略(回落自动探测)，避免把任意字符串透给解码器。
func normalizeEncoding(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return ""
	case "utf8", "utf-8":
		return "UTF-8"
	case "utf16le", "utf-16le", "utf16-le":
		return "UTF-16LE"
	case "utf16be", "utf-16be", "utf16-be":
		return "UTF-16BE"
	case "gbk", "cp936":
		return "GBK"
	case "gb18030":
		return "GB18030"
	case "big5", "big-5":
		return "Big5"
	default:
		return ""
	}
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func atof(s string) float64 {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return n
}

func parseBool(s string) bool {
	switch s {
	case "true", "1", "on", "yes":
		return true
	default:
		return false
	}
}

func randSuffix() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "rand"
	}
	return hex.EncodeToString(b)
}
