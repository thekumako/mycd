package share

import (
	"bytes"
	"cdapp-go/internal/kook"
	"cdapp-go/internal/rtc"
	"errors"
	"golang.org/x/sys/windows"
	"strings"
)

func viewers(remote int32, host, me kook.ID) []kook.ID {
	buf := make([]byte, 1024)
	for {
		n := int(rtc.Audience(remote, &buf[0], int32(len(buf))))
		if n <= len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, n)
	}
	var ids []kook.ID
	if remote == 1 {
		ids = append(ids, me)
	}
	for _, raw := range bytes.Split(buf, []byte{0}) {
		id := kook.ID(raw)
		if id != "" && id != host && id != me {
			ids = append(ids, id)
		}
	}
	return ids
}

func ViewerNames(names []string) error {
	var buf []uint16
	for _, name := range names {
		name = strings.Map(func(r rune) rune {
			if r < 32 {
				return ' '
			}
			return r
		}, name)
		encoded, err := windows.UTF16FromString(name)
		if err != nil {
			return err
		}
		buf = append(buf, encoded...)
	}
	buf = append(buf, 0)
	if rtc.ViewerNames(&buf[0]) != 0 {
		return errors.New("更新观看名单失败")
	}
	return nil
}
