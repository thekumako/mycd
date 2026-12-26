package rtc

import (
	"archive/zip"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"
)

//go:embed media.zip
var archive string

//go:embed media.json
var manifest string

var mediaDir = sync.OnceValues(func() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("定位 LocalAppData: %w", err)
	}
	return unpackPart(root, "cdapp-media.dll")
})

func Prepare() error {
	_, err := mediaDir()
	return err
}

func unpack(root string) (string, error) { return unpackPart(root, "") }

func unpackPart(root, group string) (string, error) {
	var hashes map[string]string
	if err := json.Unmarshal([]byte(manifest), &hashes); err != nil {
		return "", fmt.Errorf("读取组件清单: %w", err)
	}
	z, err := zip.NewReader(strings.NewReader(archive), int64(len(archive)))
	if err != nil {
		return "", fmt.Errorf("读取内嵌组件: %w", err)
	}
	for name := range hashes {
		if !strings.HasPrefix(name, group) {
			delete(hashes, name)
		}
	}
	if len(hashes) == 0 {
		return "", fmt.Errorf("缺少组件 %q", group)
	}
	key, err := json.Marshal(hashes)
	if err != nil {
		return "", err
	}
	version := sha256.Sum256(key)
	dir := filepath.Join(root, "cdapp-go", "runtime", hex.EncodeToString(version[:12]))
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	for _, entry := range z.File {
		name, packed := strings.CutSuffix(entry.Name, ".lzms")
		if !strings.HasPrefix(name, group) {
			continue
		}
		want, ok := hashes[name]
		if !packed || !ok || !fs.ValidPath(name) || !filepath.IsLocal(name) {
			return "", fmt.Errorf("非法组件路径 %q", entry.Name)
		}
		delete(hashes, name)
		path := filepath.Join(dir, filepath.FromSlash(name))
		match, err := verify(path, want)
		if err != nil {
			return "", err
		}
		if !match {
			if err = install(entry, path, want); err != nil {
				return "", fmt.Errorf("释放 %s: %w", path, err)
			}
		}
	}
	if len(hashes) > 0 {
		return "", fmt.Errorf("内嵌组件缺失 %d 个文件", len(hashes))
	}
	return dir, nil
}

func verify(path, want string) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	if err = errors.Join(err, f.Close()); err != nil {
		return false, fmt.Errorf("校验 %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)) == want, nil
}

func install(entry *zip.File, path, want string) (err error) {
	folder := filepath.Dir(path)
	if err = os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	tmp, err := os.CreateTemp(folder, ".cdapp-*")
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	h := sha256.New()
	err = expand(io.MultiWriter(tmp, h), in)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New("组件 SHA-256 校验失败")
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		// 并发启动时，另一进程可能已加载了同一版本的 DLL。
		ok, checkErr := verify(path, want)
		if !ok {
			return errors.Join(err, checkErr)
		}
		return nil
	}
	published = true
	return nil
}

var cabinet = windows.NewLazySystemDLL("cabinet.dll")
var newDecoder = cabinet.NewProc("CreateDecompressor")
var decode = cabinet.NewProc("Decompress")
var closeDecoder = cabinet.NewProc("CloseDecompressor")

// 每块单独使用 Windows LZMS 缓冲区格式，避免同时持有整份 DLL 的压缩和解压数据。
func expand(dst io.Writer, src io.Reader) (err error) {
	var handle uintptr
	if ok, _, e := newDecoder.Call(5, 0, uintptr(unsafe.Pointer(&handle))); ok == 0 {
		return e
	}
	defer func() {
		if ok, _, e := closeDecoder.Call(handle); ok == 0 {
			err = errors.Join(err, e)
		}
	}()
	var header [8]byte
	var packed, raw []byte
	for {
		if _, err := io.ReadFull(src, header[:]); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		n, m := binary.LittleEndian.Uint32(header[:]), binary.LittleEndian.Uint32(header[4:])
		if n == 0 || m == 0 || n > 4<<20 || m > (4<<20)+65536 {
			return fmt.Errorf("无效的组件块长度 %d/%d", n, m)
		}
		if len(packed) < int(m) {
			packed = make([]byte, m)
		}
		if len(raw) < int(n) {
			raw = make([]byte, n)
		}
		if _, err := io.ReadFull(src, packed[:m]); err != nil {
			return err
		}
		var written uintptr
		if ok, _, e := decode.Call(handle, uintptr(unsafe.Pointer(&packed[0])), uintptr(m), uintptr(unsafe.Pointer(&raw[0])), uintptr(n), uintptr(unsafe.Pointer(&written))); ok == 0 {
			return e
		}
		if written != uintptr(n) {
			return fmt.Errorf("组件解压长度错误 %d/%d", written, n)
		}
		if _, err := dst.Write(raw[:n]); err != nil {
			return err
		}
	}
}
