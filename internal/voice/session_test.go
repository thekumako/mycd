package voice

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestVoiceDescriptions(t *testing.T) {
	tx, rx, err := peers()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	defer rx.Close()
	var j join
	j.RtpConfig.Audio.Ptime = 60
	_, _, err = offer(tx, j)
	if err != nil {
		t.Fatal(err)
	}
	var remote transport
	err = json.Unmarshal([]byte(fmt.Sprintf(`{"iceParameters":{"usernameFragment":"test","password":"0123456789abcdefghijklmno"},"iceCandidates":[{"foundation":1,"protocol":"udp","ip":"127.0.0.1","port":45000,"type":"host","priority":1076302079}],"dtlsParameters":{"fingerprints":[{"algorithm":"sha-256","value":"%s"}]}}`, strings.Repeat("AB:", 31)+"CD")), &remote)
	if err != nil {
		t.Fatal(err)
	}
	ans, err := remote.session(nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.SetRemoteDescription(ans); err != nil {
		t.Fatal(err)
	}
	var list []consumer
	for i := 1; i <= 3; i++ {
		if i == 3 {
			list[0].closed = true
		} else {
			var item consumer
			if err = json.Unmarshal([]byte(fmt.Sprintf(`{"id":"stream%d","rtpParameters":{"codecs":[{"payloadType":100,"mimeType":"audio/opus"}],"encodings":[{"ssrc":%d}],"rtcp":{"cname":"test"}}}`, i, i)), &item); err != nil {
				t.Fatal(err)
			}
			list = append(list, item)
		}
		desc, err := remote.session(list, i)
		if err != nil {
			t.Fatal(err)
		}
		if err = rx.SetRemoteDescription(desc); err != nil {
			t.Fatal(err)
		}
		a, err := rx.CreateAnswer(nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(a.SDP, "m=audio 0 ") {
			t.Fatal("远端音轨被拒绝")
		}
		if err = rx.SetLocalDescription(a); err != nil {
			t.Fatal(err)
		}
	}
}
