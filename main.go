package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const appName = "招标信息采集器"
const version = "1.2.1"

//go:embed ui/wechat.png
var wechatPNG []byte

//go:embed ui/index.html
var indexHTML string

var lastPoll atomic.Int64
var nowFn = time.Now

type app struct {
	st  *Store
	c   *Crawler
	lic *License
	tok string
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		v = map[string]any{"error": err.Error(), "expired": errors.Is(err, errExpired)}
	}
	json.NewEncoder(w).Encode(v)
}

func openable(u string) error {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" || p.Scheme != "http" && p.Scheme != "https" {
		return errors.New("网址无效")
	}
	return openURL(p.String())
}

func (a *app) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(a.tok)) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'self'")
		w.Write([]byte(strings.NewReplacer("__TOKEN__", a.tok, "__WECHAT__", base64.StdEncoding.EncodeToString(wechatPNG)).Replace(indexHTML)))
	})
	api := func(name string, f func(body []byte) (any, error)) {
		mux.HandleFunc("/api/"+name, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.NotFound(w, r)
				return
			}
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(a.tok)) != 1 {
				http.Error(w, "forbidden", 403)
				return
			}
			var raw json.RawMessage
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&raw); err != nil {
				reply(w, nil, err)
				return
			}
			v, err := f(raw)
			reply(w, v, err)
		})
	}
	ok := map[string]bool{"ok": true}
	api("meta", func([]byte) (any, error) {
		var src []KV
		for _, k := range []string{"1", "2", "6", "3", "4", "5"} {
			src = append(src, KV{k, srcNames[k]})
		}
		return map[string]any{"version": version, "today": today(), "minDate": addDays(today(), -364), "biz": bizNames, "groups": groups, "provs": provinces, "srcs": src, "srcBiz": srcBiz, "sectors": sectorNames()}, nil
	})
	api("state", func([]byte) (any, error) {
		lastPoll.Store(time.Now().Unix())
		a.c.mu.Lock()
		defer a.c.mu.Unlock()
		ss := a.c.sites
		if ss == nil {
			ss = []Site{}
		}
		m := map[string]any{"checks": a.c.checks, "catalogVersion": a.c.cat.Version, "testing": a.c.testing, "count": a.st.Len(), "sites": ss, "captcha": a.c.capImg, "running": a.c.running}
		ck := map[string]Check{}
		for k, v := range a.c.checks {
			ck[k] = v
		}
		m["checks"] = ck
		if a.c.job != nil {
			j := *a.c.job
			m["left"] = len(j.Queue)
			j.Queue = nil
			j.Warns = append([]string{}, j.Warns...)
			m["job"] = j
		}
		return m, nil
	})
	api("list", func(b []byte) (any, error) {
		var f Filter
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, err
		}
		if f.Limit <= 0 || f.Limit > 1000 {
			f.Limit = 100
		}
		return a.st.List(f), nil
	})
	api("start", func(b []byte) (any, error) {
		var p Params
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		if err := a.lic.Check(); err != nil {
			return nil, err
		}
		return ok, a.c.Start(p)
	})
	api("pause", func([]byte) (any, error) { a.c.Pause(); return ok, nil })
	api("resume", func([]byte) (any, error) {
		if err := a.lic.Check(); err != nil {
			return nil, err
		}
		return ok, a.c.Resume()
	})
	api("license", func([]byte) (any, error) { return a.lic.Status(), nil })
	api("activate", func(b []byte) (any, error) {
		var p struct{ Code string }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		return a.lic.Activate(p.Code)
	})
	api("delay", func(b []byte) (any, error) {
		var p struct{ N int }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		a.c.SetDelay(p.N)
		return ok, nil
	})
	api("cancel", func([]byte) (any, error) { a.c.Cancel(); return ok, nil })
	api("captcha", func(b []byte) (any, error) {
		var p struct {
			Code    string
			Refresh bool
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		if p.Refresh {
			return ok, a.c.RefreshCaptcha()
		}
		a.c.Captcha(strings.TrimSpace(p.Code))
		return ok, nil
	})
	api("flag", func(b []byte) (any, error) {
		var p struct {
			ID         string
			Read, Star *bool
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		return ok, a.st.Flag(p.ID, p.Read, p.Star)
	})
	api("detail", func(b []byte) (any, error) {
		var p struct{ ID string }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		r, found := a.st.Get(p.ID)
		if !found {
			return nil, errors.New("这条信息已不在列表里")
		}
		d, err := a.c.Detail(r)
		return d, err
	})
	api("open", func(b []byte) (any, error) {
		var p struct{ URL string }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		return ok, openable(p.URL)
	})
	api("sites", func(b []byte) (any, error) {
		var p []Site
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		return ok, a.c.SaveSites(p)
	})
	api("catalog", func([]byte) (any, error) {
		a.c.mu.Lock()
		defer a.c.mu.Unlock()
		return a.c.cat, nil
	})
	api("updatecatalog", func([]byte) (any, error) {
		m, err := a.c.UpdateCatalog()
		return map[string]string{"msg": m}, err
	})
	api("check", func(b []byte) (any, error) {
		var p struct{ IDs []string }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		return ok, a.c.CheckSites(p.IDs)
	})
	api("testsite", func(b []byte) (any, error) {
		var s Site
		if err := json.Unmarshal(b, &s); err != nil {
			return nil, err
		}
		u, err := url.Parse(strings.ReplaceAll(strings.TrimSpace(s.URL), "{page}", "1"))
		if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
			return nil, errors.New("网址不对，要以 http:// 或 https:// 开头")
		}
		s.URL = strings.TrimSpace(s.URL)
		rs, err := a.c.fetchSite(s, 1)
		if err != nil {
			return nil, err
		}
		if len(rs) == 0 {
			return nil, errors.New("没有识别到带日期的招标链接。请填“公告列表”那一页的网址；内容靠脚本加载的网站目前采不了")
		}
		n := len(rs)
		return map[string]any{"total": n, "items": rs[:min(n, 5)]}, nil
	})
	api("clear", func([]byte) (any, error) {
		a.c.Pause()
		return ok, a.st.Clear()
	})
	api("export", func(b []byte) (any, error) {
		if err := a.lic.Check(); err != nil {
			return nil, err
		}
		var f Filter
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, err
		}
		f.Offset, f.Limit = 0, 0
		rs := a.st.List(f).Items
		if len(rs) == 0 {
			return nil, errors.New("当前列表是空的，没有内容可导出")
		}
		if len(rs) > 1000000 {
			return nil, errors.New("超过 Excel 的行数上限，请先筛选")
		}
		p := filepath.Join(downloads(), "招标信息_"+time.Now().Format("20060102_150405")+".xlsx")
		if err := writeXlsx(p, rs); err != nil {
			return nil, err
		}
		reveal(p)
		return map[string]any{"path": p, "n": len(rs)}, nil
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, _, _ := net.SplitHostPort(r.Host); h != "127.0.0.1" {
			http.Error(w, "forbidden", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func main() {
	if !firstInstance() {
		return
	}
	dir := dataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fatal("无法创建数据目录：" + err.Error())
	}
	st, err := openStore(filepath.Join(dir, "records.jsonl"))
	if err != nil {
		fatal("无法读取本地数据：" + err.Error())
	}
	k := make([]byte, 16)
	rand.Read(k)
	lic := &License{machine: machineCode(machineID()), pub: licensePublicKey, now: nowFn}
	lic.files = trialFiles(dir)
	lic.code = filepath.Join(filepath.Dir(lic.files[len(lic.files)-1]), "license.key") // 卸载清数据时不会删掉
	a := &app{lic: lic, st: st, c: newCrawler(st, dir), tok: hex.EncodeToString(k)}
	ln, err := net.Listen("tcp", listenAddr())
	if err != nil {
		fatal("启动失败：" + err.Error())
	}
	go http.Serve(ln, a.handler())
	runWindow("http://"+ln.Addr().String()+"/?t="+a.tok, dir)
	a.c.Pause()
}
