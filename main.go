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
const version = "1.4.2"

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
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20)).Decode(&raw); err != nil {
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
		return map[string]any{"version": version, "today": today(), "minDate": addDays(today(), -364), "biz": bizNames, "works": workNames, "groups": groups, "provs": provinces, "cities": gaz().cities, "srcs": src, "srcBiz": srcBiz, "sectors": sectorNames()}, nil
	})
	api("state", func([]byte) (any, error) {
		lastPoll.Store(time.Now().Unix())
		a.c.mu.Lock()
		defer a.c.mu.Unlock()
		ss := a.c.sites
		if ss == nil {
			ss = []Site{}
		}
		m := map[string]any{"count": a.st.Len(), "sites": ss, "captcha": a.c.capImg, "running": a.c.running}
		if a.c.job != nil {
			j := *a.c.job
			m["left"], m["leftSites"], m["asks"] = len(j.Queue), len(j.Sites), len(j.Asks)
			j.Queue, j.Sites = nil, nil
			j.Asks = append([]Ask{}, j.Asks...)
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
	api("prefs", func(b []byte) (any, error) { // 界面上的选择；每次启动端口不同，浏览器自带的存储留不住
		f := filepath.Join(a.c.dir, "prefs.json")
		if string(b) == "{}" {
			if v, err := os.ReadFile(f); err == nil && json.Valid(v) {
				return json.RawMessage(v), nil
			}
			return map[string]any{}, nil
		}
		return ok, os.WriteFile(f, b, 0o644)
	})
	api("act", func(b []byte) (any, error) { // 要验证码的官网：open 弹出网页，skip 跳过，skipall 都跳过
		var p struct{ Act string }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		a.c.Act(p.Act)
		return ok, nil
	})
	api("openpage", func(b []byte) (any, error) {
		var p struct{ ID string }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		_, err := a.c.OpenPage(p.ID)
		return ok, err
	})
	api("grab", func(b []byte) (any, error) {
		var p struct{ ID, URL, HTML string }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		return a.c.Grab(p.ID, p.URL, p.HTML)
	})
	api("pageclosed", func(b []byte) (any, error) {
		var p struct{ N int }
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		pageClosed(p.N)
		return ok, nil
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
			Skip    bool
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		if p.Skip {
			a.c.SkipCaptcha()
			return ok, nil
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
		if id := a.c.loginSite(p.URL); id != "" { // 要登录的网站在软件自己的窗口里看，登录状态才还在
			_, err := a.c.openPageAt(id, p.URL)
			return ok, err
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
		return map[string]any{"sites": a.c.all}, nil
	})
	api("updatecatalog", func([]byte) (any, error) {
		m, err := a.c.UpdateCatalog()
		return map[string]string{"msg": m}, err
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
		if s.Login {
			return nil, errors.New("要登录的网站请先保存，再点“打开网页”，登录后看软件能不能认出公告")
		}
		pg, err := a.c.fetchPage(strings.ReplaceAll(s.URL, "{page}", "1"))
		if err != nil {
			return nil, err
		}
		rs := pg.recs(s)
		if len(rs) == 0 && pg.wantsLogin() {
			return nil, errors.New("这个网站看起来要登录，请勾上“要登录”再保存")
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
	if len(os.Args) > 1 && os.Args[1] == "--browse" {
		browse()
		return
	}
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
	lic.Use(0, st.Len())                                                               // 旧版采到的也算
	st.quota, st.used = lic.Quota, func(n int) { lic.Use(n, 0) }
	a := &app{lic: lic, st: st, c: newCrawler(st, dir), tok: hex.EncodeToString(k)}
	ln, err := net.Listen("tcp", listenAddr())
	if err != nil {
		fatal("启动失败：" + err.Error())
	}
	a.c.api, a.c.tok = "http://"+ln.Addr().String(), a.tok
	go http.Serve(ln, a.handler())
	runWindow("http://"+ln.Addr().String()+"/?t="+a.tok, dir)
	a.c.Pause()
	a.c.closePage()
}
