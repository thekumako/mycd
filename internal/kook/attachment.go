package kook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const UploadLimit = 5 << 20

type Attachment struct {
	Name, URL string
	Size      int64
}

func (m *Message) readAttachment(raw json.RawMessage) error {
	if m.Type != 2 && m.Type != 3 && m.Type != 4 && m.Type != 8 {
		return nil
	}
	if m.Type == 4 && strings.HasPrefix(strings.TrimSpace(m.Content), "[") && json.Valid([]byte(m.Content)) {
		m.Type = 10
		return nil
	}
	if len(raw) > 0 && raw[0] == '[' {
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return err
		}
		raw = nil
		if len(list) > 0 {
			raw = list[0]
		}
	}
	if len(raw) > 0 && raw[0] == '{' {
		var info struct {
			Attachment
			DisplayName string
			FileSize    int64
		}
		if err := json.Unmarshal(raw, &info); err != nil {
			return fmt.Errorf("消息 %s 的附件: %w", m.ID, err)
		}
		m.File = info.Attachment
		if m.File.Name == "" {
			m.File.Name = info.DisplayName
		}
		if m.File.Size == 0 {
			m.File.Size = info.FileSize
		}
	}
	if m.File.URL == "" {
		m.File.URL = m.Content
	}
	if m.Type == 2 && m.Content == "" {
		m.Content = m.File.URL
	}
	return nil
}

type LocalFile struct {
	path string
	info os.FileInfo
	png  []byte
}

func PickFile(path string) (LocalFile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return LocalFile{}, fmt.Errorf("读取文件: %w", err)
	}
	switch {
	case !info.Mode().IsRegular() || strings.ContainsAny(info.Name(), "\r\n"):
		return LocalFile{}, errors.New("请选择普通文件")
	case info.Size() == 0:
		return LocalFile{}, errors.New("不能上传空文件")
	case info.Size() > UploadLimit:
		return LocalFile{}, errors.New("文件超过 5 MB 上限")
	}
	return LocalFile{path: path, info: info}, nil
}

func ClipboardPNG(data []byte) (LocalFile, error) {
	if len(data) > UploadLimit {
		return LocalFile{}, errors.New("截图超过 5 MB 上限")
	}
	if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
		return LocalFile{}, fmt.Errorf("剪贴板 PNG 无效: %w", err)
	}
	return LocalFile{png: bytes.Clone(data)}, nil
}

func (file LocalFile) Name() string {
	if file.png != nil {
		return "截图.png"
	}
	return filepath.Base(file.path)
}
func (file LocalFile) Size() int64 {
	if file.png != nil {
		return int64(len(file.png))
	}
	return file.info.Size()
}

type Asset struct {
	URL  string
	Kind int
}

type uploadReader struct {
	reader   *bytes.Reader
	progress func(int)
	total    int
}

func (r *uploadReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.progress(100 * (r.total - r.reader.Len()) / r.total)
	}
	return n, err
}

func (file LocalFile) content() ([]byte, error) {
	if file.png != nil {
		return file.png, nil
	}
	f, err := os.Open(file.path)
	if err != nil {
		return nil, fmt.Errorf("打开附件: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取附件信息: %w", err)
	}
	if !os.SameFile(info, file.info) || info.Size() != file.info.Size() || !info.ModTime().Equal(file.info.ModTime()) {
		return nil, errors.New("文件已改变，请重新选择")
	}
	data, err := io.ReadAll(io.LimitReader(f, UploadLimit+1))
	if err != nil {
		return nil, fmt.Errorf("读取附件: %w", err)
	}
	if int64(len(data)) != info.Size() {
		return nil, errors.New("文件大小已改变，请重新选择")
	}
	return data, nil
}

func (c *Client) Upload(ctx context.Context, file LocalFile, progress func(int)) (Asset, error) {
	if err := ctx.Err(); err != nil {
		return Asset{}, err
	}
	data, err := file.content()
	if err != nil {
		return Asset{}, err
	}
	kind := 4
	switch http.DetectContentType(data) {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		kind = 2
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", file.Name())
	if err != nil {
		return Asset{}, fmt.Errorf("创建上传表单: %w", err)
	}
	if _, err = part.Write(data); err != nil {
		return Asset{}, fmt.Errorf("写入附件: %w", err)
	}
	if err = writer.Close(); err != nil {
		return Asset{}, fmt.Errorf("完成上传表单: %w", err)
	}
	const path = "/api/v3/asset/create"
	reader := &uploadReader{bytes.NewReader(body.Bytes()), progress, body.Len()}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, reader)
	if err != nil {
		return Asset{}, fmt.Errorf("创建附件请求: %w", err)
	}
	req.ContentLength = int64(body.Len())
	req.Header.Set("Content-Type", writer.FormDataContentType())
	var res struct{ URL string }
	if err = c.do(req, path, &res); err != nil {
		return Asset{}, err
	}
	u, err := url.Parse(res.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return Asset{}, errors.New("上传响应缺少有效 HTTPS 资源地址")
	}
	return Asset{res.URL, kind}, nil
}

func (c *Client) SendAsset(ctx context.Context, ch Channel, file Asset, quote ID, nonce string) error {
	return c.createMessage(ctx, ch, file.Kind, file.URL, quote, nonce)
}
