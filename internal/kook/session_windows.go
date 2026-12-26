package kook

import (
	"bytes"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"unsafe"
)

func protectSession(input []byte, seal bool) ([]byte, error) {
	if len(input) == 0 || len(input) > 1<<20 {
		return nil, errors.New("登录数据长度无效")
	}
	purpose := []byte("mycd/kook/session/v1")
	entropy := windows.DataBlob{Size: uint32(len(purpose)), Data: &purpose[0]}
	in := windows.DataBlob{Size: uint32(len(input)), Data: &input[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, fmt.Errorf("Windows 登录保护失败: %w", err)
	}
	buf := unsafe.Slice(out.Data, out.Size)
	result := bytes.Clone(buf)
	clear(buf)
	if _, err = windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(out.Data)))); err != nil {
		clear(result)
		return nil, fmt.Errorf("释放登录数据失败: %w", err)
	}
	return result, nil
}

func (c *Client) ProtectedSession() ([]byte, error) {
	b := []byte(c.token)
	defer clear(b)
	return protectSession(b, true)
}

func OpenSession(data []byte) (*Client, error) {
	b, err := protectSession(data, false)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	if len(b) == 0 {
		return nil, errors.New("登录信息为空")
	}
	return &Client{token: string(b)}, nil
}
