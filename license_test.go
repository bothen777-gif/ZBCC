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
	if s := l.Status(); s.State != "free" || s.Until != "2027-03-27" || s.Left != 90 || s.Expired {
		t.Fatalf("%+v", s)
	}
	now = at("2027-03-27")
	if l.Check() != nil {
		t.Fatal("最后一天应还能用")
	}
	now = at("2027-03-28")
	if l.Check() == nil {
		t.Fatal("满三个月应到期")
	}
	now = at("2027-01-05") // 回拨时间
	if l.Check() == nil {
		t.Fatal("回拨时间不应延长")
	}
	os.Remove(l.files[0])
	os.WriteFile(l.files[1], []byte(strings.Replace(string(must(os.ReadFile(l.files[1]))), `"first":1`, `"first":9`, 1)), 0o644)
	os.WriteFile(l.files[0], must(os.ReadFile(l.files[1])), 0o644)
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
	if l.Check() != nil {
		t.Fatal()
	}
	now = at("2029-12-29")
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
