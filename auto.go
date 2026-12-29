package main

import (
	"bytes"
	"errors"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// 目录里的大多数官网只有首页网址。软件自己从首页找“招标采购”一类的栏目，找到后记住，下次直接采。

const siteWorkers = 10 // 同时采几个不同的官网；同一个网站始终一页一页慢慢来

type Cols struct {
	URLs []string `json:"u"`
	At   string   `json:"t"`
}

type page struct {
	raw []byte // 已转成 UTF-8
	doc *html.Node
	url *url.URL
}

var jumpRe = regexp.MustCompile(`(?i)<meta[^>]+http-equiv=["']?refresh["']?[^>]+url=\s*['"]?([^"'>\s]+)|(?:window\.|top\.|self\.)?location(?:\.href)?\s*=\s*["']([^"']+)["']|location\.replace\(["']([^"']+)["']\)`)
var recordRe = regexp.MustCompile(`(?s)<record>\s*<!\[CDATA\[(.*?)\]\]>`)

func (c *Crawler) fetchPage(u string) (*page, error) {
	swapped := false
	for hop := 0; ; hop++ {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
		req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		r, err := c.hs.Do(req)
		if err != nil && !swapped && !os.IsTimeout(err) { // 有的网站只开了 http 或只开了 https
			swapped = true
			if strings.HasPrefix(u, "https://") {
				u = "http://" + u[8:]
			} else {
				u = "https://" + strings.TrimPrefix(u, "http://")
			}
			hop--
			continue
		}
		if err != nil {
			return nil, errors.New("打不开：" + err.Error())
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		if r.StatusCode != 200 {
			return nil, &statusErr{r.StatusCode}
		}
		rd, err := charset.NewReader(bytes.NewReader(b), r.Header.Get("Content-Type"))
		if err != nil {
			return nil, err
		}
		if b, err = io.ReadAll(rd); err != nil {
			return nil, err
		}
		if len(b) < 3000 && hop < 2 { // 只有一句跳转的空壳首页
			if m := jumpRe.FindSubmatch(b); m != nil {
				if n, err := r.Request.URL.Parse(string(m[1]) + string(m[2]) + string(m[3])); err == nil && strings.HasPrefix(n.Scheme, "http") && n.String() != u {
					u = n.String()
					continue
				}
			}
		}
		if m := recordRe.FindAllSubmatch(b, -1); m != nil { // 有的建站系统把列表放在数据块里
			for _, x := range m {
				b = append(append(append(b, "<div>"...), x[1]...), "</div>"...)
			}
		}
		d, err := html.Parse(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		return &page{b, d, r.Request.URL}, nil
	}
}

var strongCol = regexp.MustCompile(`招标|招投标|投标|采购|公共资源|交易公告|交易信息|比选|询价`)
var weakCol = regexp.MustCompile(`^(?:最新|政务|政府|部门|本局|本级)?(?:通知|公示|通告|公告)[、·/]?(?:公告|公示|通告|通知|栏|信息)?$`)
var midCol = regexp.MustCompile(`^(?:政务|政府|区务|县务|市务)?(?:信息)?公开$|主动公开|重点领域|财政信息|政务信息`)
var notCol = regexp.MustCompile(`法规|政策|卖场|指南|办事|登录|系统|中介|解读|目录|投诉|专家|下载|培训|商城|规划`)
var newsWord = regexp.MustCompile(`会议|召开|培训|通报|讲话|解读|办法|条例|规定|制度|指南|工作方案|动态|领导小组|系统升级|公务员|选调|招聘|人大代表|部署|调研|推进会|一图读懂|的意见|专家库|警示|处罚`)

// links 找出像招标栏目的链接，招标采购类在前，通知公告类在后。
func (p *page) links() (strong, weak, mid []string) {
	seen := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			t := strings.ReplaceAll(text(n), " ", "")
			if t == "" || len([]rune(t)) > 14 && attr(n, "title") != "" {
				t = strings.TrimSpace(attr(n, "title"))
			}
			if l := len([]rune(t)); l >= 2 && l <= 14 && !notCol.MatchString(t) {
				s, w, m := strongCol.MatchString(t), weakCol.MatchString(t), midCol.MatchString(t)
				if s || w || m {
					if u, err := p.url.Parse(strings.TrimSpace(attr(n, "href"))); err == nil && sameSite(u, p.url) {
						u.Fragment = ""
						k := u.String()
						if k != p.url.String() && !seen[k] {
							seen[k] = true
							if s {
								strong = append(strong, k)
							} else if w {
								weak = append(weak, k)
							} else {
								mid = append(mid, k)
							}
						}
					}
				}
			}
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			walk(k)
		}
	}
	walk(p.doc)
	return
}

func sameSite(a, b *url.URL) bool {
	if a.Scheme != "http" && a.Scheme != "https" {
		return false
	}
	return baseHost(a.Hostname()) == baseHost(b.Hostname())
}

// baseHost 去掉 www 这一级：www.a.gov.cn 和 zfcg.a.gov.cn 算同一个网站。
func baseHost(h string) string {
	p := strings.Split(strings.ToLower(h), ".")
	if len(p) > 3 && strings.HasSuffix(h, ".gov.cn") {
		p = p[len(p)-3:]
	}
	return strings.Join(p, ".")
}

var pagerRe = regexp.MustCompile(`createPage(?:HTML)?\w*\(\s*(?:["'][^"']*["']\s*,\s*)?(\d+)\s*,\s*(\d+)\s*,\s*["']([\w-]+)["']\s*,\s*["'](\w+)["']`)

// next 找下一页的网址。
func (p *page) next() string {
	out := ""
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if out != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			switch strings.Trim(strings.ReplaceAll(text(n)+attr(n, "title"), " ", ""), "[]") {
			case "下一页", "下页", "后一页", "下一页>", "下一页>>", "下一页»", ">", "›", "»", "下一页下一页", "下页下页":
				h := strings.TrimSpace(attr(n, "href"))
				if u, err := p.url.Parse(h); h != "" && !strings.HasPrefix(h, "#") && err == nil && sameSite(u, p.url) && u.String() != p.url.String() {
					out = u.String()
				}
			}
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			walk(k)
		}
	}
	walk(p.doc)
	if out == "" {
		if m := pagerRe.FindSubmatch(p.raw); m != nil {
			total, _ := strconv.Atoi(string(m[1]))
			cur, _ := strconv.Atoi(string(m[2]))
			if cur+1 < total {
				if u, err := p.url.Parse(string(m[3]) + "_" + strconv.Itoa(cur+1) + "." + string(m[4])); err == nil && u.String() != p.url.String() {
					out = u.String()
				}
			}
		}
	}
	return out
}

func (p *page) recs(s Site) []Rec {
	rs := listDoc(p.doc, p.url, s)
	if s.Kind != "auto" {
		return rs
	}
	k := rs[:0]
	for _, r := range rs { // 综合栏目里混着新闻和政策
		if !newsWord.MatchString(r.Title) {
			k = append(k, r)
		}
	}
	return k
}

// discover 从首页找招标栏目，最多看 14 个页面。
func (c *Crawler) discover(s Site, pause func() bool) ([]string, error) {
	c.mu.Lock()
	k, ok := c.cols[s.ID]
	c.mu.Unlock()
	if ok && (len(k.URLs) > 0 && k.At > addDays(today(), -30) || len(k.URLs) == 0 && k.At > addDays(today(), -5)) {
		return k.URLs, nil
	}
	home, err := c.fetchPage(s.URL)
	if err != nil {
		return nil, err
	}
	strong, weak, mid := home.links()
	seen := map[string]bool{home.url.String(): true}
	var out []string
	visit := func(q []string, limit int, deep bool) bool {
		for i := 0; i < len(q) && i < limit && len(out) < 8 && len(seen) < 14; i++ {
			if seen[q[i]] {
				continue
			}
			seen[q[i]] = true
			if !pause() {
				return false
			}
			p, err := c.fetchPage(q[i])
			if err != nil {
				continue
			}
			all := s
			all.All = true // 通知公告栏里今天没有招标，不等于以后没有：只要是带日期的列表就记住
			if len(p.recs(s)) >= 2 || len(listDoc(p.doc, p.url, all)) >= 6 {
				out = append(out, q[i])
				continue
			}
			sub, sw, _ := p.links() // 中转页，再往下找一层
			if len(sub) == 0 && deep {
				sub = sw
			}
			for _, x := range sub {
				if !seen[x] && len(q) < 16 {
					q = append(q, x)
				}
			}
		}
		return true
	}
	if !visit(strong, 16, false) {
		return nil, errStopped
	}
	if len(out) < 3 && !visit(weak, 3, false) {
		return nil, errStopped
	}
	if len(out) == 0 && !visit(mid, 6, true) { // 首页上没有，去“政务公开”里找
		return nil, errStopped
	}
	c.mu.Lock()
	c.cols[s.ID] = Cols{out, today()}
	c.mu.Unlock()
	return out, nil
}

var errStopped = errors.New("已暂停")

// runSite 采完一个官网，返回读到的条数、新增条数。
func (c *Crawler) runSite(stop chan struct{}, s Site, p Params) (seen, added int, err error) {
	pause := func() bool {
		c.mu.Lock()
		d := p.Delay
		if c.job != nil {
			d = c.job.P.Delay
		}
		d = c.siteDelay(s.ID, d)
		c.mu.Unlock()
		return c.wait(stop, time.Duration(float64(d)*(0.8+0.6*rand.Float64())*float64(c.unitDur)))
	}
	save := func(rs []Rec) error {
		rs = p.inCats(p.inRegion(rs))
		n, e := c.st.Add(rs)
		seen += len(rs)
		added += n
		return e
	}
	if s.Kind == "zcy" || len(s.Pages) > 0 || strings.Contains(s.URL, "{page}") {
		for _, u := range c.siteUnits(s, p) {
			for try := 0; ; {
				rs, more, e := c.crawlSite(s, u)
				if errors.Is(e, errCaptcha) || refused(e) {
					return seen, added, e
				}
				if e != nil && try == 0 && !errors.Is(e, errNoList) {
					try++
					if !c.wait(stop, 5*c.unitDur) {
						return seen, added, errStopped
					}
					continue
				}
				if e != nil {
					err = e
					break
				}
				if e := save(rs); e != nil {
					return seen, added, e
				}
				if !pause() {
					return seen, added, errStopped
				}
				if !more {
					break
				}
				u.Page++
			}
		}
		if seen > 0 {
			err = nil
		}
		return
	}
	var cols []string
	if s.Kind == "auto" {
		if cols, err = c.discover(s, pause); err != nil {
			return
		}
	} else {
		first, e := c.fetchPage(s.URL)
		if e != nil {
			return 0, 0, e
		}
		if cols = []string{s.URL}; len(first.recs(s)) == 0 { // 填的是首页而不是列表页
			if first.wantsLogin() {
				return 0, 0, errLogin
			}
			if cols, err = c.discover(s, pause); err != nil {
				return
			}
		}
	}
	gs := map[string]bool{}
	for _, g := range p.Groups {
		gs[groupName(g)] = true
	}
	for _, u := range cols {
		for n := 0; u != "" && n < 30; n++ {
			if !pause() {
				return seen, added, errStopped
			}
			pg, e := c.fetchPage(u)
			if e != nil {
				break
			}
			rs := pg.recs(s)
			var keep []Rec
			fresh := false
			for _, r := range rs {
				if _, ok := c.st.Get(r.ID); !ok {
					fresh = true
				}
				if r.Date >= p.From && r.Date <= p.To && (len(gs) == 0 || gs[r.Group]) {
					keep = append(keep, r)
				}
			}
			if e := save(keep); e != nil {
				return seen, added, e
			}
			u = ""
			if len(rs) > 0 && rs[len(rs)-1].Date >= p.From && (fresh || n < 2) { // 列表最后一条还在范围内才往后翻
				u = pg.next()
			}
		}
	}
	return
}

const slowDelay = 8 // 界面上的“慢”，单位秒

// siteDelay 用户自己加的网站固定用慢速；总速度选得更慢时跟着更慢。需持锁。
func (c *Crawler) siteDelay(id string, d int) int {
	for _, s := range c.sites {
		if s.ID == id {
			return max(d, slowDelay)
		}
	}
	return d
}

var errLogin = errors.New("要登录")

// wantsLogin 页面上有密码框。
func (p *page) wantsLogin() bool {
	found := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		found = found || n.Type == html.ElementNode && n.Data == "input" && strings.EqualFold(attr(n, "type"), "password")
		for k := n.FirstChild; k != nil && !found; k = k.NextSibling {
			walk(k)
		}
	}
	walk(p.doc)
	return found
}

func refused(err error) bool {
	var se *statusErr
	return errors.As(err, &se) && (se.code == 403 || se.code == 405 || se.code == 410 || se.code == 412 || se.code == 418 || se.code == 429)
}
