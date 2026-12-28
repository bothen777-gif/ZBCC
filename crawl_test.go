package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fake struct{ id, src, biz, stage, date, prov, city, plat string }

func mock(t *testing.T, all []fake) (*httptest.Server, *atomic.Int64) {
	var n atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/data/area.js", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `var cityJson = {"370000":[{"id":"370000","name":"省本级"},{"id":"370100","name":"济南市"},{"id":"370200","name":"青岛市"}]}`+"\r\n\r\n")
	})
	mux.HandleFunc("/data/platform.js", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `var platformJson = {"provincePlatform":{},"centralPlatform":[{"id":"A,1","name":"甲"},{"id":"B","name":"乙"}]}`)
	})
	mux.HandleFunc("/information/pubTradingInfo/getTradList", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f := func(k string) string { return r.PostForm.Get(k) }
		switch k := n.Add(1); {
		case k == 3:
			fmt.Fprint(w, `{"code":800,"message":"x"}`)
			return
		case k == 5:
			w.WriteHeader(502)
			return
		case k == 7:
			fmt.Fprint(w, `<html>maintenance</html>`)
			return
		case k >= 10 && k <= 11 && r.Header.Get("X-Pass-Token") != "tok#ab12":
			fmt.Fprint(w, `{"code":829,"captchaToken":"tok","captchaImage":"aGk="}`)
			return
		}
		pg, _ := strconv.Atoi(f("PAGENUMBER"))
		if pg > 50 {
			fmt.Fprint(w, `{"code":804,"message":"请细化查询条件后再次检索！"}`)
			return
		}
		var hit []fake
		for _, x := range all {
			ok := func(k, v string) bool { return f(k) == "" || f(k) == v }
			if x.src == f("SOURCE_TYPE") && ok("DEAL_CLASSIFY", x.biz) && ok("DEAL_STAGE", x.stage) && ok("DEAL_PROVINCE", x.prov) && ok("DEAL_CITY", x.city) && ok("BID_PLATFORM", x.plat) && x.date >= f("TIMEBEGIN") && x.date <= f("TIMEEND") {
				hit = append(hit, x)
			}
		}
		tot := min(len(hit), 1000)
		rs := []map[string]any{}
		for i := (pg - 1) * 20; i < min(pg*20, tot); i++ {
			x := hit[i]
			rs = append(rs, map[string]any{"id": x.id, "publishTime": x.date, "title": "某某道路工程施工&amp;监理招标公告" + x.id, "url": "/information/deal/html/a/" + x.id + ".html", "informationType": x.stage, "provinceText": "山东省", "city": nil, "transactionSourcesPlatformText": nil})
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]any{"total": tot, "pages": (tot + 19) / 20, "records": rs}})
	})
	return httptest.NewServer(mux), &n
}

// 验证：超过 1000 条上限时能自动拆分采全；频繁提示、断网、验证码、暂停续采都不丢数据。
func TestCrawlComplete(t *testing.T) {
	d0, d1 := today(), addDays(today(), -1)
	var all []fake
	add := func(n int, x fake) {
		for i := 0; i < n; i++ {
			x.id = fmt.Sprintf("r%06d", len(all))
			all = append(all, x)
		}
	}
	add(900, fake{src: "1", biz: "02", stage: "0201", date: d0, prov: "370000", city: "370100"})
	add(700, fake{src: "1", biz: "02", stage: "0201", date: d0, prov: "370000", city: "370200"})
	add(300, fake{src: "1", biz: "02", stage: "0201", date: d0, prov: "110000"})
	add(450, fake{src: "1", biz: "02", stage: "0201", date: d1, prov: "440000"})
	add(55, fake{src: "1", biz: "01", stage: "0101", date: d1, prov: "440000"})
	add(800, fake{src: "2", biz: "01", stage: "0101", date: d0, plat: "A,1"})
	add(600, fake{src: "2", biz: "01", stage: "0101", date: d0, plat: "B"})
	noise := len(all)
	add(30, fake{src: "1", biz: "01", stage: "0104", date: d1, prov: "440000"})
	srv, _ := mock(t, all)
	defer srv.Close()
	baseURL = srv.URL
	dir := t.TempDir()
	st, err := openStore(dir + "/r.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	c := newCrawler(st, dir)
	c.unitDur = time.Microsecond * 10
	if err := c.Start(Params{From: d1, To: d0, Srcs: []string{"1", "2"}, Groups: []string{"T"}}); err != nil {
		t.Fatal(err)
	}
	paused, caps := false, 0
	for end := time.Now().Add(60 * time.Second); ; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("超时 %+v", c.job.Msg)
		}
		c.mu.Lock()
		s, img, pg := c.job.State, c.capImg, c.job.Pages
		c.mu.Unlock()
		if s == "captcha" && img != "" {
			caps++
			code := "ab12"
			c.Captcha(code)
		}
		if !paused && pg > 40 { // 模拟关掉软件再打开
			paused = true
			c.Pause()
			time.Sleep(20 * time.Millisecond)
			c.st.f.Close()
			if st, err = openStore(dir + "/r.jsonl"); err != nil {
				t.Fatal(err)
			}
			c = newCrawler(st, dir)
			c.unitDur = time.Microsecond * 10
			if c.job.State != "paused" {
				t.Fatal("未恢复任务")
			}
			if err := c.Resume(); err != nil {
				t.Fatal(err)
			}
		}
		if s == "done" {
			break
		}
	}
	if st.Len() != noise || caps == 0 || !paused {
		t.Fatalf("应采 %d 条，实际 %d，验证码 %d", noise, st.Len(), caps)
	}
	t.Logf("采全 %d 条，%d 页，提醒 %v", st.Len(), c.job.Pages, c.job.Warns)
	r := st.List(Filter{Biz: []string{"政府采购"}, Limit: 5})
	if r.Total != 2350 || r.Facets["biz"]["工程建设"] != 1455 {
		t.Fatal("筛选计数错误", r.Total, r.Facets["biz"])
	}
	if !strings.Contains(r.Items[0].Title, "施工&监理") {
		t.Fatal(r.Items[0].Title)
	}
	tr := true
	st.Flag(r.Items[0].ID, &tr, &tr)
	st.Clear()
	st.f.Close()
	if st, _ = openStore(dir + "/r.jsonl"); st.Len() != 1 || !st.l[0].Read {
		t.Fatal("清空后应保留收藏")
	}
	if err := writeXlsx(dir+"/a.xlsx", r.Items); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(dir + "/a.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	z.Close()
}

func TestParseList(t *testing.T) {
	h := `<ul class="nav"><li><a href="/x">招标公告栏目总入口链接</a></li></ul><ul>
<li><a href="./202612/t20261224_1.html" title="某县2025-01-01水库除险加固工程施工招标公告全称">某县水库除险加固...</a><span>2026-12-24</span></li>
<li><span>[12-23]</span><a href="b.html">某市政府采购办公设备竞争性磋商公告</a></li>
<li><a href="javascript:;">某市道路工程施工招标公告</a><span>2026-12-24</span></li>
<li><a href="c.html">关于召开春节座谈会的通知公告</a><span>2026-12-24</span></li></ul>
<table><tr><td><a href="d.html">某中学食堂食材配送中标结果公告</a></td><td>2026年12月2日</td></tr></table>
<div><a href="/e/20261220/9.html">某区污水管网改造工程监理招标</a></div><a href="f.html"><p>某镇道路养护项目采购更正公告</p><span>2026.12.19</span></a>`
	u, _ := url.Parse("https://a.gov.cn/zb/index.html")
	rs, err := parseList([]byte(h), u, Site{Name: "A"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-12-24 某县2025-01-01水库除险加固工程施工招标公告全称 工程建设 招标公告", today()[:4] + "-12-23", "2026-12-02 某中学食堂食材配送中标结果公告 其他 结果公示", "2026-12-20", "2026-12-19 某镇道路养护项目采购更正公告 政府采购 变更澄清"}
	if len(rs) != len(want) {
		t.Fatalf("%d: %+v", len(rs), rs)
	}
	for i, w := range want {
		g := strings.Join([]string{rs[i].Date, rs[i].Title, rs[i].Biz, rs[i].Group}, " ")
		if !strings.HasPrefix(g, w) {
			t.Errorf("%q != %q", g, w)
		}
	}
}

// 真实官网列表的写法（北京、永嘉、沙县、郑州水利局）。
func TestRealLists(t *testing.T) {
	for _, x := range []struct{ h, date, title string }{
		{`<li><a href="//www.ccgp-beijing.gov.cn/xxgg/qjxxgg/qjfbgg/2026/12/b.htm" target="_parent">[开发区]荣华街道党群服务中心物业管理服务政府采购项目废标公告</a><span class="datetime" style="float: right">2026-12-28</span></li>`, "2026-12-28", "[开发区]荣华街道党群服务中心物业管理服务政府采购项目废标公告"},
		{`<li> <a href="/jyxx/003001/003001001/20261102/8.html" class="trade-info" title="永嘉县岩头镇锦园村居家养老服务照料中心提升工程"> <div><p>永嘉县岩头镇锦园村居家养老服务照料中心提升工程</p></div><span>2026-11-02</span></a></li>`, "2026-11-02", "永嘉县岩头镇锦园村居家养老服务照料中心提升工程"},
		{`<li><span class="bf-pass"> 2026-12-14 </span> <a href="./202612/t20261214_2343203.htm" title="沙县区2026年监测图斑技术服务项目竞争性磋商公告">沙县区2026年监测图斑技术服务项目竞争性磋商公告</a></li>`, "2026-12-14", "沙县区2026年监测图斑技术服务项目竞争性磋商公告"},
		{`<ul><a href="https://zzsl.zhengzhou.gov.cn/tzgg2/1.jhtml"><span>郑州市尖岗水库巡逻艇更新购置项目竞争性磋商公告（三次）</span> <em>2026-12-10</em></a><a href="https://zzsl.zhengzhou.gov.cn/tzgg2/2.jhtml"><span>另一条</span><em>2026-12-09</em></a></ul>`, "2026-12-10", "郑州市尖岗水库巡逻艇更新购置项目竞争性磋商公告（三次）"},
	} {
		u, _ := url.Parse("https://a.gov.cn/")
		rs, err := parseList([]byte(x.h), u, Site{Name: "A", All: true, Prov: "浙江"})
		if err != nil || len(rs) != 1 || rs[0].Date != x.date || rs[0].Title != x.title {
			t.Errorf("%+v", rs)
		}
	}
}

func TestDetail(t *testing.T) {
	d, err := parseDetail([]byte(`<p class="p_o"><span>发布时间：2026-12-24 23:59</span><span class='detail_url'><a href="https://ggzy.yn.gov.cn/#/x?a=1&b=公告">原文</a></span></p><div id="mycontent"><script>alert(1)</script><p onclick="x()">正文<span style='display: none'>guid</span></p><img src=x onerror=alert(1)><a href="javascript:1">坏</a><table><tr><td colspan='3' style="x">格</td></tr></table></div>`))
	if err != nil || d.Orig != "https://ggzy.yn.gov.cn/#/x?a=1&b=公告" || d.Time == "" {
		t.Fatal(d, err)
	}
	if d.HTML != `<div><p>正文</p><a>坏</a><table><tbody><tr><td colspan="3">格</td></tr></tbody></table></div>` {
		t.Fatal(d.HTML)
	}
}

func TestCatalog(t *testing.T) {
	if _, err := parseCatalog(catalogJSON); err != nil {
		t.Fatal(err)
	}
	// 去重与单位类型
	a, b := titleKey("关于智慧教育助力越城区教育高质量发展建设项目的公开招标公告[绍兴市嘉华项目管理有限公司]"), titleKey("智慧教育助力越城区教育高质量发展建设项目公开招标公告")
	if a == "" || a != b {
		t.Fatal(a, b)
	}
	if titleKey("招标文件正文.pdf") != "" {
		t.Fatal("短标题不应参与去重")
	}
	for s, w := range map[string]string{"浙江天弘招标代理有限公司关于杭州市丁桥医院净化空调项目的综合比选公告": "政府", "响水县灌江水务有限责任公司聚合氯化铝采购项目招标公告": "国有企业", "某县水利局水库除险加固招标公告（某某咨询有限公司）": "政府"} {
		if g := ownerOf("1", s); g != w {
			t.Errorf("%s: %s", s, g)
		}
	}
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/portal/category", func(w http.ResponseWriter, r *http.Request) {
		calls++
		var q struct {
			PageNo           int
			CategoryCode     string
			PublishDateBegin string
		}
		json.NewDecoder(r.Body).Decode(&q)
		if q.CategoryCode == "BAD" {
			w.WriteHeader(429)
			fmt.Fprint(w, `{"success":false,"code":"NEED_CAPTCHA"}`)
			return
		}
		d := []map[string]any{}
		for i := (q.PageNo - 1) * 100; i < min(q.PageNo*100, 230); i++ {
			d = append(d, map[string]any{"articleId": fmt.Sprint(q.CategoryCode, i, "+/=="), "title": fmt.Sprintf("关于某街道第%d号道路养护采购项目的竞争性磋商公告", i), "publishDate": time.Now().UnixMilli(), "districtName": "越城区", "pathName": "非招标公告"})
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"data": map[string]any{"total": 230, "data": d}}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	dir := t.TempDir()
	st, _ := openStore(dir + "/r.jsonl")
	st.Add([]Rec{{ID: "x", Title: "某街道第7号道路养护采购项目竞争性磋商公告", Date: today(), Group: "招标公告", Src: "地方公共资源交易平台"}})
	c := newCrawler(st, dir)
	c.unitDur = time.Microsecond * 10
	c.cat = &Catalog{Sites: []Site{{ID: "a", Name: "甲网", Prov: "浙江", Kind: "zcy", URL: srv.URL, PID: "1", Codes: map[string][]string{"T": {"T1"}, "C": {"C1"}}},
		{ID: "b", Name: "乙网", Prov: "贵州", Kind: "zcy", URL: srv.URL, PID: "1", Codes: map[string][]string{"T": {"BAD", "BAD", "BAD"}}}}}
	if err := c.Start(Params{From: today(), To: today(), Sites: []string{"a", "b"}, Groups: []string{"T"}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3000; i++ {
		time.Sleep(time.Millisecond)
		c.mu.Lock()
		s := c.job.State
		c.mu.Unlock()
		if s == "done" {
			break
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job.State != "done" || st.Len() != 230 || calls != 4 || len(c.job.Warns) != 1 || !c.checks["a"].OK || c.checks["b"].OK {
		t.Fatal(c.job.State, st.Len(), calls, c.job.Warns, c.checks)
	}
}
