package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLicense(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	sign := func(m string, day int) string {
		if day == 0 {
			return base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte("hengdao-license:v1:"+m)))
		}
		return base64.RawURLEncoding.EncodeToString(append([]byte{2, byte(day >> 8), byte(day)}, ed25519.Sign(key, []byte(fmt.Sprintf("hengdao-license:v2:%s:%d", m, day)))...))
	}
	at := func(s string) time.Time {
		x, _ := time.ParseInLocation("2006-01-02 15", s+" 12", time.Local)
		return x
	}
	d := t.TempDir()
	now := at("2026-12-28")
	l := &License{machine: machineCode("x"), files: []string{d + "/a/t", d + "/b/t"}, code: d + "/code", pub: base64.RawURLEncoding.EncodeToString(pub), now: func() time.Time { return now }}
	if s := l.Status(); s.State != "free" || s.Left != 100 || s.Expired || l.Quota() != 100 {
		t.Fatalf("%+v", s)
	}
	now = at("2027-06-01") // 不看天数
	l.Use(60, 0)
	if s := l.Status(); s.Left != 40 || l.Check() != nil {
		t.Fatalf("%+v", s)
	}
	os.Remove(l.files[0]) // 只剩一份也认
	os.Remove(l.files[0] + ".n")
	if s := l.Status(); s.Left != 40 {
		t.Fatalf("%+v", s)
	}
	q := string(must(os.ReadFile(l.files[1] + ".n")))
	for _, f := range l.files { // 改记录、删记录都不能多采
		os.WriteFile(f+".n", []byte(strings.Replace(q, `"used":60`, `"used":10`, 1)), 0o644)
	}
	if s := l.Status(); s.Left != 0 {
		t.Fatalf("%+v", s)
	}
	for _, f := range l.files {
		os.Remove(f)
		os.Remove(f + ".n")
	}
	old := trial{First: now.Unix() - 9*86400, Seen: now.Unix()} // 从旧版升级上来
	old.Mac = l.seal(old)
	for _, f := range l.files {
		writeFile(f, old)
	}
	if s := l.Status(); s.Left != 100 {
		t.Fatalf("%+v", s)
	}
	l.Use(0, 3256) // 旧版已经采了很多
	if l.Check() == nil || l.Quota() != 0 {
		t.Fatal("超过 100 条应要求注册")
	}
	now = at("2027-12-29")
	l.Status()
	// 错误的码
	for _, bad := range []string{"", "abc", sign("AAAA-BBBB-CCCC-DDDD", 0), sign(l.machine, 30000)[4:]} {
		if _, err := l.Activate(bad); err == nil {
			t.Fatal("不该通过", bad)
		}
	}
	if _, err := l.Activate(sign(l.machine, dayOf(at("2027-01-01")))); err == nil || !strings.Contains(err.Error(), "到期") {
		t.Fatal(err)
	}
	c := sign(l.machine, dayOf(at("2029-12-28")))
	s, err := l.Activate(" " + c[:30] + "\n" + c[30:])
	if err != nil || s.State != "timed" || s.Until != "2029-12-28" {
		t.Fatal(s, err)
	}
	now = at("2029-12-28")
	if l.Check() != nil || l.Quota() != forever {
		t.Fatal()
	}
	now = at("2027-12-30")
	l.Status()
	now = at("2029-12-29")
	l.Status()
	now = at("2029-12-01") // 回拨时间
	if l.Check() == nil {
		t.Fatal("按年注册应到期")
	}
	if s, err = l.Activate(sign(l.machine, 0)); err != nil || s.State != "forever" {
		t.Fatal(s, err)
	}
	now = at("2060-01-01")
	if l.Check() != nil {
		t.Fatal()
	}
	if _, err = l.Activate(sign(l.machine, 60000)); err == nil {
		t.Fatal()
	}
	// 与横道图的 license.js 互验：设置 LIC_FIX=机器码|公钥|终身码|按年码|到期日
	if f := strings.Split(os.Getenv("LIC_FIX"), "|"); len(f) == 5 {
		if readCode(f[0], f[2], f[1]) != forever || fmt.Sprint(readCode(f[0], f[3], f[1])) != f[4] {
			t.Fatal("和现有生成器的格式不一致")
		}
		t.Log("与 license.js 互验通过")
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// 采满 100 条正好停下，注册后接着采，一条不漏。
func TestQuotaStop(t *testing.T) {
	st, _ := openStore(t.TempDir() + "/r")
	left := 100
	st.quota, st.used = func() int { return left }, func(n int) { left -= n }
	c := newCrawler(st, t.TempDir())
	stop := make(chan struct{})
	c.job, c.running, c.stop = &Job{State: "running"}, true, stop
	mk := func(p int) (rs []Rec) {
		for i := 0; i < 20; i++ {
			rs = append(rs, Rec{ID: fmt.Sprint(p, "-", i), Title: fmt.Sprintf("第%d批第%d号道路养护工程招标公告", p, i), Date: "2026-12-28", Biz: "工程建设"})
		}
		return
	}
	c.add(mk(0)[:7])
	for p := 1; p < 5; p++ {
		if n, err := c.add(mk(p)); n != 20 || err != nil || !c.running {
			t.Fatal(p, n, err)
		}
	}
	n, err := c.add(mk(5))
	if n != 13 || err == nil || st.Len() != 100 || c.running || !c.job.Full || c.job.State != "paused" {
		t.Fatal(n, err, st.Len(), c.job)
	}
	if n, err := c.add(mk(6)); n != 0 || err == nil {
		t.Fatal(n, err)
	}
	left = forever
	if n, err := c.add(mk(5)); n != 7 || err != nil {
		t.Fatal(n, err)
	}
}
