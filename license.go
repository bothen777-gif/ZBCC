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

// 免费采 100 条，之后凭注册码使用，离线验证。这里只有公钥，只能验证注册码；签发要用作者自己保管的私钥。
// 第一把是本软件专用的；第二把与“施工横道图”共用，以前发出去的注册码继续有效。
// 终身码只有签名（64 字节）；按年的码前面多 3 个字节：版本 2 + 到期日（1970 年起第几天，当天还能用）。
const licensePublicKey = "tT33ISbaj7kFm0VVbFjnjxSS52Z39Y5RrAMi7eydIXI kxpIotbjukKrzfKUlpSf96nPMTnnZf3ifyEp3fV8JH0"

const forever = math.MaxInt32

// freeLimit 没有注册时一共能采多少条，清空列表、重装都不会重新算。
const freeLimit = 100

var errExpired = errors.New("要注册后才能继续采集和导出")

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

// trial 的格式和 1.2.0 到 1.4.1 版相同，那些版本按 First 起算免费天数。
type trial struct {
	First int64  `json:"first"`
	Seen  int64  `json:"seen"`
	Mac   string `json:"mac"`
}

// newMark 写在 First 里：用过新版后，再装回旧版会显示免费期早已用完，要注册才能用。
const newMark = 1

// quota 单独放一个文件，旧版不会碰到它。
type quota struct {
	Used int    `json:"used"`
	Mac  string `json:"mac"`
}

type License struct {
	mu      sync.Mutex
	machine string
	files   []string // 试用记录存两份，取用得最多的那份
	code    string
	pub     string
	now     func() time.Time
}

type LicStatus struct {
	State   string `json:"state"` // free timed forever
	Expired bool   `json:"expired"`
	Until   string `json:"until"`
	Left    int    `json:"left"`  // 免费还能采几条
	Limit   int    `json:"limit"` // 免费一共几条
	Machine string `json:"machine"`
}

func (l *License) mac(s string) string {
	m := hmac.New(sha256.New, []byte("zb-trial:"+l.machine))
	m.Write([]byte(s))
	return hex.EncodeToString(m.Sum(nil))
}
func (l *License) seal(t trial) string   { return l.mac(fmt.Sprintf("%d:%d", t.First, t.Seen)) }
func (l *License) sealUsed(n int) string { return l.mac(fmt.Sprintf("used:%d", n)) }

// clock 记住见过的最晚时间和免费采过的条数：把电脑时间往回调不会延长使用期。add 是新采的条数，least 是至少算多少条。
func (l *License) clock(add, least int) (today, used int) {
	seen, marked, have := l.now().Unix(), false, false
	for _, f := range l.files {
		var t trial
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &t) == nil && t.Mac == l.seal(t) {
			seen, marked = max(seen, t.Seen), marked || t.First == newMark
		}
		var q quota
		if b, err := os.ReadFile(f + ".n"); err == nil && json.Unmarshal(b, &q) == nil && q.Mac == l.sealUsed(q.Used) {
			used, have = max(used, q.Used), true
		}
	}
	if marked && !have { // 用过新版，条数记录却没了
		used = freeLimit
	}
	used = max(used, least) + add
	t := trial{First: newMark, Seen: seen}
	t.Mac = l.seal(t)
	for _, f := range l.files {
		os.MkdirAll(filepath.Dir(f), 0o755)
		writeFile(f+".n", quota{used, l.sealUsed(used)})
		writeFile(f, t)
	}
	return dayOf(time.Unix(seen, 0)), used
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
	today, used := l.clock(0, 0)
	if c == forever {
		return LicStatus{State: "forever", Machine: l.machine}
	}
	if c > 0 {
		return LicStatus{State: "timed", Until: isoOf(c), Expired: c < today, Machine: l.machine}
	}
	left := max(0, freeLimit-used)
	return LicStatus{State: "free", Left: left, Limit: freeLimit, Expired: left == 0, Machine: l.machine}
}

// Quota 还能再收多少条。
func (l *License) Quota() int {
	switch s := l.Status(); {
	case s.Expired:
		return 0
	case s.State == "free":
		return s.Left
	}
	return forever
}

// Use 记下免费采到的条数。least 用来补上旧版已经采到的。
func (l *License) Use(n, least int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.saved() == 0 {
		l.clock(n, least)
	}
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
	today, _ := l.clock(0, 0)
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
