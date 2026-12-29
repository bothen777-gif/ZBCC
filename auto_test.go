//go:build !windows

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPortals(t *testing.T) {
	v, ps := parsePortals(portalsTSV)
	if v < 1 || len(ps) < 8000 {
		t.Fatal(v, len(ps))
	}
	ids, pn := map[string]bool{}, map[string]bool{"中央": true, "兵团": true}
	for _, p := range provinces {
		pn[p.Name] = true
	}
	for _, s := range ps {
		u, err := url.Parse(s.URL)
		if ids[s.ID] || !pn[s.Prov] || s.Name == "" || err != nil || !strings.HasSuffix(u.Hostname(), ".gov.cn") {
			t.Fatal(s)
		}
		ids[s.ID] = true
	}
}

// 首页跳转 → 政务公开中转页 → 招标栏目，两页；要验证码的网站弹出网页由用户处理；拒绝访问的跳过。
func TestAutoSites(t *testing.T) {
	d := today()
	hits := map[string]int{}
	mux := http.NewServeMux()
	page := func(p, body string) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			c := *r.URL
			hits[c.Path]++
			if r.URL.Path != p {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, "<html><meta charset=utf-8><body>"+body)
		})
	}
	pad := strings.Repeat("<p>政务信息</p>", 300)
	page("/", `<script>window.location.href="/index/main.html"</script>`)
	page("/index/main.html", pad+`<a href="/zc/">采购政策</a><a href="/zfcg/">政府采购</a><a href="http://other.example.com/x/">招标网</a>`)
	page("/zfcg/", pad+`<ul><li><a href="gg/index.html">招标公告</a></li></ul>`)
	li := func(n int, day string) string {
		return fmt.Sprintf(`<li><a href="/a/%d.html">某县第%d小学操场改造工程招标公告</a><span>%s</span></li>`, n, n, day)
	}
	page("/zfcg/gg/index.html", pad+"<ul>"+li(1, d)+li(2, d)+`<li><a href="/a/9.html">全县召开政府采购培训会议的通知</a><span>`+d+`</span></li></ul><script>createPageHTML(3, 0, "index", "html");</script>`)
	page("/zfcg/gg/index_1.html", pad+"<ul>"+li(3, addDays(d, -1))+li(4, "2020-01-01")+"</ul>")
	page("/zfcg/gg/index_2.html", pad+"<ul>"+li(5, "2020-01-01")+"</ul>")
	a := httptest.NewServer(mux)
	defer a.Close()
	no := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits["no"]++; w.WriteHeader(403) }))
	defer no.Close()
	capt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, pad+"请输入验证码") }))
	defer capt.Close()

	run := func(mode string) (*Crawler, *Store) {
		dir := t.TempDir()
		st, _ := openStore(dir + "/r.jsonl")
		c := newCrawler(st, dir)
		c.unitDur = time.Millisecond
		c.sites = []Site{{ID: "a", Name: "某县政府", URL: a.URL + "/", Kind: "auto", Prov: "安徽"}, {ID: "no", Name: "拒绝", URL: no.URL, Kind: "auto"},
			{ID: "cap", Name: "江苏政府采购网", URL: capt.URL, Kind: "page", Prov: "江苏"}, {ID: "dead", Name: "不通", URL: "http://127.0.0.1:1/", Kind: "page"}}
		if err := c.Start(Params{From: addDays(d, -3), To: d, Sites: []string{"a", "no", "cap", "dead"}, Page: mode}); err != nil {
			t.Fatal(err)
		}
		return c, st
	}
	until := func(c *Crawler, s string) {
		t.Helper()
		for i := 0; i < 800; i++ {
			c.mu.Lock()
			x := c.job.State
			c.mu.Unlock()
			if x == s {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("等不到 %s：%+v", s, c.job)
	}
	c, st := run("skip")
	until(c, "done")
	if st.Len() != 3 || c.job.SitesHit != 1 || c.job.SiteTotal != 4 {
		t.Fatalf("条数 %d %+v", st.Len(), c.job)
	}
	if hits["no"] != 1 || hits["/zc/"] != 0 || hits["/zfcg/gg/index_2.html"] != 0 {
		t.Fatal(hits)
	}
	if x := c.cols["a"].URLs; len(x) != 1 || !strings.HasSuffix(x[0], "/gg/index.html") {
		t.Fatal(x)
	}

	c, st = run("ask")
	until(c, "page")
	c.Act("open")
	for i := 0; i < 100; i++ {
		c.mu.Lock()
		f := c.pageClose
		c.mu.Unlock()
		if f != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	h := `<table><tr href="/jiangsu/details.html?id=1"><td><a>南京市某学校食堂设备采购项目公开招标公告</a></td><td>` + d + `</td></tr>
	<tr><td><a href="javascript:void(0)" onclick="go(2)">镇江市某医院保洁服务采购竞争性磋商公告</a></td><td>` + d + `</td></tr>
	<tr><td><a href="javascript:;">镇江市某医院旧楼改造工程招标公告</a></td><td>2020-01-01</td></tr></table>`
	g, err := c.Grab("cap", "http://www.ccgp-jiangsu.gov.cn/jiangsu/s.html", h)
	if err != nil || g.Found != 3 || g.Added != 2 || !g.Done {
		t.Fatal(g, err)
	}
	if g, _ := c.Grab("cap", "http://www.ccgp-jiangsu.gov.cn/jiangsu/s.html", h); g.Added != 0 {
		t.Fatal("重复收了", g)
	}
	pageClosed(shell.n)
	until(c, "done")
	if st.Len() != 5 {
		t.Fatal(st.Len())
	}
	c, _ = run("ask")
	until(c, "page")
	c.Pause()
	if err := c.Resume(); err != nil {
		t.Fatal(err)
	}
	until(c, "page")
	c.Act("skipall")
	until(c, "done")
}

func TestMineSlow(t *testing.T) {
	n := 0
	var at []time.Time
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		at = append(at, time.Now())
		n++
		fmt.Fprintf(w, `<meta charset=utf-8><ul><li><a href="/a/%d1">某县第%d号道路养护工程招标公告</a>%s</li></ul><a href="/p%d">下一页</a>`, n, n, today(), n)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	run := func(mine bool, delay int) time.Duration {
		at, n = nil, n+100
		st, _ := openStore(t.TempDir() + "/r")
		c := newCrawler(st, t.TempDir())
		c.unitDur = 5 * time.Millisecond
		s := Site{ID: "m", Name: "我加的", URL: srv.URL + "/"}
		if mine {
			c.sites = []Site{s}
		}
		stop := make(chan struct{})
		go func() { time.Sleep(600 * time.Millisecond); close(stop) }()
		c.runSite(stop, s, Params{From: addDays(today(), -1), To: today(), Delay: delay})
		if len(at) < 4 {
			t.Fatal("页数太少", len(at))
		}
		return at[len(at)-1].Sub(at[0]) / time.Duration(len(at)-1)
	}
	u := 5 * time.Millisecond
	if a, b, c := run(false, 4), run(true, 4), run(true, 15); a > 7*u || b < 6*u || c < 12*u {
		t.Fatal("间隔", a, b, c)
	}
}

func TestLoginSite(t *testing.T) {
	in := false
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if in {
			fmt.Fprint(w, "ok")
			return
		}
		w.WriteHeader(401)
	})
	mux.HandleFunc("/form", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<meta charset=utf-8><form>用户名<input><input type="password"></form>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	st, _ := openStore(t.TempDir() + "/r")
	c := newCrawler(st, t.TempDir())
	c.unitDur = time.Millisecond
	c.sites = []Site{{ID: "a", Name: "勾了登录", URL: srv.URL + "/list", Login: true}, {ID: "b", Name: "没勾但有密码框", URL: srv.URL + "/form"}}
	if err := c.Start(Params{From: today(), To: today(), Sites: []string{"a", "b"}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{2, 1} {
		n := 0
		for i := 0; i < 500; i++ {
			time.Sleep(10 * time.Millisecond)
			c.mu.Lock()
			if c.job.State == "page" && len(c.job.Asks) == want {
				if n = want; !c.job.Asks[0].Login {
					n = -1
				}
			}
			c.mu.Unlock()
			if n != 0 {
				break
			}
		}
		if n != want {
			t.Fatal("没有请用户登录", n, want)
		}
		c.Act("skip")
	}
	for i := 0; i < 300; i++ {
		c.mu.Lock()
		d := c.job.State == "done"
		c.mu.Unlock()
		if d {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if c.loginSite(srv.URL+"/a/1.html") != "a" || c.loginSite("http://x.gov.cn/") != "" {
		t.Fatal()
	}
	if _, err := c.Detail(Rec{URL: srv.URL + "/a/1.html"}); err == nil || !strings.Contains(err.Error(), "登录") {
		t.Fatal(err)
	}
}
