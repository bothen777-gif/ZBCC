package main

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// 前三个月免费，之后凭注册码使用，离线验证。这里只有公钥，只能验证注册码；签发要用作者自己保管的私钥。
// 第一把是本软件专用的；第二把与“施工横道图”共用，以前发出去的注册码继续有效。
// 终身码只有签名（64 字节）；按年的码前面多 3 个字节：版本 2 + 到期日（1970 年起第几天，当天还能用）。
const licensePublicKey = "tT33ISbaj7kFm0VVbFjnjxSS52Z39Y5RrAMi7eydIXI kxpIotbjukKrzfKUlpSf96nPMTnnZf3ifyEp3fV8JH0"

const forever = math.MaxInt32

var errExpired = errors.New("使用期已到，注册后才能继续采集和导出")

func machineCode(raw string) string {
	const a = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 不含易混的 I O 0 1
	h := sha256.Sum256([]byte("zhaobiao:" + raw))
	var b strings.Builder
	for i := 0; i < 16; i++ {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(a[h[i]%32])
	}
	return b.String()
}

func dayOf(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}
func isoOf(day int) string { return time.Unix(int64(day)*86400, 0).UTC().Format("2006-01-02") }
func freeEnd(day int) int {
	return dayOf(time.Unix(int64(day)*86400, 0).UTC().AddDate(0, 3, 0))
}

var notCode = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// readCode 返回最后能用的一天；0 表示注册码不对。pub 可以有几把公钥，用空格隔开。
func readCode(machine, code, pub string) int {
	for _, p := range strings.Fields(pub) {
		if d := readCode1(machine, code, p); d != 0 {
			return d
		}
	}
	return 0
}

func readCode1(machine, code, pub string) int {
	b, err := base64.RawURLEncoding.DecodeString(notCode.ReplaceAllString(code, ""))
	k, err2 := base64.RawURLEncoding.DecodeString(pub)
	if err != nil || err2 != nil || len(k) != ed25519.PublicKeySize {
		return 0
	}
	if len(b) == 64 && ed25519.Verify(k, []byte("hengdao-license:v1:"+machine), b) {
		return forever
	}
	if len(b) == 67 && b[0] == 2 {
		if d := int(b[1])<<8 | int(b[2]); ed25519.Verify(k, []byte(fmt.Sprintf("hengdao-license:v2:%s:%d", machine, d)), b[3:]) {
			return d
		}
	}
	return 0
}

type trial struct {
	First int64  `json:"first"`
	Seen  int64  `json:"seen"`
	Mac   string `json:"mac"`
}

type License struct {
	mu      sync.Mutex
	machine string
	files   []string // 试用记录存两份，取最早的开始时间
	code    string
	pub     string
	now     func() time.Time
}

type LicStatus struct {
	State   string `json:"state"` // free timed forever
	Expired bool   `json:"expired"`
	Until   string `json:"until"`
	Left    int    `json:"left"`
	Machine string `json:"machine"`
}

func (l *License) seal(t trial) string {
	m := hmac.New(sha256.New, []byte("zb-trial:"+l.machine))
	fmt.Fprintf(m, "%d:%d", t.First, t.Seen)
	return hex.EncodeToString(m.Sum(nil))
}

// clock 记住见过的最晚时间和第一次使用的时间：把电脑时间往回调不会延长使用期。
func (l *License) clock() (today, free int) {
	n := l.now().Unix()
	first, seen := n, n
	for _, f := range l.files {
		var t trial
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &t) == nil && t.Mac == l.seal(t) {
			first, seen = min(first, t.First), max(seen, t.Seen)
		}
	}
	t := trial{First: first, Seen: seen}
	t.Mac = l.seal(t)
	for _, f := range l.files {
		os.MkdirAll(filepath.Dir(f), 0o755)
		writeFile(f, t)
	}
	return dayOf(time.Unix(seen, 0)), freeEnd(dayOf(time.Unix(first, 0))) - 1
}

func (l *License) saved() int {
	b, err := os.ReadFile(l.code)
	if err != nil {
		return 0
	}
	return readCode(l.machine, string(b), l.pub)
}

func (l *License) status() LicStatus {
	c := l.saved()
	today, free := l.clock()
	if c == forever {
		return LicStatus{State: "forever", Machine: l.machine}
	}
	until := max(free, c)
	s := LicStatus{State: "free", Until: isoOf(until), Left: max(0, until-today+1), Expired: until < today, Machine: l.machine}
	if c >= free {
		s.State = "timed"
	}
	return s
}

func (l *License) Status() LicStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status()
}

func (l *License) Check() error {
	if l.Status().Expired {
		return errExpired
	}
	return nil
}

func (l *License) Activate(code string) (LicStatus, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, old := readCode(l.machine, code, l.pub), l.saved()
	today, _ := l.clock()
	switch {
	case c == 0:
		return LicStatus{}, errors.New("注册码不对。请确认是用这台电脑的机器码生成的，并且复制完整")
	case c < today:
		return LicStatus{}, fmt.Errorf("这个注册码在 %s 已经到期，请向作者索取新的", isoOf(c))
	case old == forever && c != forever:
		return LicStatus{}, errors.New("这台电脑已经是终身注册，不用再填了")
	case old > c:
		return LicStatus{}, fmt.Errorf("现在的注册到 %s，比这个注册码还长，不用换", isoOf(old))
	}
	if err := os.WriteFile(l.code, []byte(notCode.ReplaceAllString(code, "")), 0o644); err != nil {
		return LicStatus{}, errors.New("注册信息保存失败：" + err.Error())
	}
	return l.status(), nil
}
