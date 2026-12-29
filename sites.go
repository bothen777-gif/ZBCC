package main

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Site 用户自己添加的官网列表页。网址里可写 {page} 表示页码。
type Site struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	Biz  string `json:"biz"`

	// 以下只用于内置目录
	Prov  string              `json:"prov,omitempty"`
	Level string              `json:"level,omitempty"`
	Dept  string              `json:"dept,omitempty"`
	Kind  string              `json:"kind,omitempty"`
	PID   string              `json:"pid,omitempty"`
	City  string              `json:"city,omitempty"`
	Page  string              `json:"page,omitempty"` // 要用户自己操作的查询页
	Note  string              `json:"note,omitempty"`
	Codes map[string][]string `json:"codes,omitempty"`
	Pages map[string][]string `json:"pages,omitempty"` // 按信息类型分开的列表页
	All   bool                `json:"all,omitempty"`   // 栏目里全是招标信息，不再按关键词过滤
	Login bool                `json:"login,omitempty"` // 要登录的网站，由用户在弹出的网页里登录
	Loose bool                `json:"-"`               // 弹出网页里的条目可能没有链接
}

func (c *Crawler) site(id string) Site {
	for _, s := range c.sites {
		if s.ID == id {
			return s
		}
	}
	if s, ok := c.byID[id]; ok {
		return s
	}
	return Site{Name: "已删除的网站"}
}

func (c *Crawler) SaveSites(ss []Site) error {
	for i := range ss {
		s := &ss[i]
		s.Name, s.URL = strings.TrimSpace(s.Name), strings.TrimSpace(s.URL)
		u, err := url.Parse(strings.ReplaceAll(s.URL, "{page}", "1"))
		if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("“%s”的网址不对，要以 http:// 或 https:// 开头", s.Name)
		}
		if s.Name == "" {
			s.Name = u.Host
		}
		if s.ID == "" {
			s.ID = fmt.Sprintf("s%d%d", time.Now().UnixNano(), i)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sites = ss
	return writeFile(c.dir+"/sites.json", ss)
}

var errNoList = errors.New("没有识别到带日期的招标链接")

func (c *Crawler) crawlSite(s Site, u Unit) ([]Rec, bool, error) {
	if s.Kind == "zcy" {
		rs, total, err := c.zcyPage(s, u)
		return rs, err == nil && len(rs) > 0 && u.Page*100 < min(total, zcyCap+1000), err
	}
	if u.Stage != "" {
		s.URL = u.Stage
	}
	rs, err := c.fetchSite(s, u.Page)
	for i := range rs {
		if u.Group != "" {
			rs[i].Group = groupName(u.Group)
			rs[i].Info = rs[i].Group
		}
	}
	if err != nil {
		if u.Page > 1 { // 翻过末页
			return nil, false, nil
		}
		return nil, false, err
	}
	if u.Page == 1 && len(rs) == 0 && u.Stage == "" {
		return nil, false, errNoList
	}
	var out []Rec
	gs := set(u.Groups)
	oldest, fresh := "9999", false
	for _, r := range rs {
		if r.Date < oldest {
			oldest = r.Date
		}
		if _, ok := c.st.Get(r.ID); !ok {
			fresh = true
		}
		if r.Date >= u.From && r.Date <= u.To && (len(gs) == 0 || gs[r.Group]) {
			out = append(out, r)
		}
	}
	more := strings.Contains(s.URL, "{page}") && len(rs) > 0 && oldest >= u.From && u.Page < 50 && (fresh || u.Page < 3)
	return out, more, nil
}

var bidWord = regexp.MustCompile(`招标|采购|磋商|谈判|询价|比选|中标|成交|竞价|竞买|竞拍|出让|投标|资格预审|遴选|标段|挂牌|公开选取|询比`)
var fullDate = regexp.MustCompile(`(20\d\d)\s*[-/.年]\s*(\d{1,2})\s*[-/.月]\s*(\d{1,2})`)
var urlDate = regexp.MustCompile(`(20\d\d)[-/]?([01]\d)[-/]?([0-3]\d)`)
var shortDate = regexp.MustCompile(`(?:^|[^\d-])([01]?\d)[-/月]([0-3]?\d)(?:日|[^\d-]|$)`)

func mkDate(y, m, d string) string {
	a, _ := strconv.Atoi(m)
	b, _ := strconv.Atoi(d)
	s := fmt.Sprintf("%s-%02d-%02d", y, a, b)
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return ""
	}
	return s
}

func (c *Crawler) fetchSite(s Site, n int) ([]Rec, error) {
	p, err := c.fetchPage(strings.ReplaceAll(s.URL, "{page}", strconv.Itoa(n)))
	if err != nil {
		return nil, err
	}
	return p.recs(s), nil
}

func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}

func text(n *html.Node) string {
	var b strings.Builder
	var w func(*html.Node)
	w = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data + " ")
		}
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			w(k)
		}
	}
	w(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func countLinks(n *html.Node) int {
	c := 0
	if n.Type == html.ElementNode && n.Data == "a" && len([]rune(text(n))) >= 8 {
		c++
	}
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		c += countLinks(k)
	}
	return c
}

func parseList(b []byte, base *url.URL, s Site) ([]Rec, error) {
	doc, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return listDoc(doc, base, s), nil
}

func listDoc(doc *html.Node, base *url.URL, s Site) []Rec {
	var out []Rec
	seen := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			if r, ok := linkRec(n, base, s); ok && !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, r)
			}
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			walk(k)
		}
	}
	walk(doc)
	return out
}

func linkRec(n *html.Node, base *url.URL, s Site) (Rec, bool) {
	t := text(n)
	if a := strings.TrimSpace(attr(n, "title")); len(a) > len(t) || strings.Contains(t, "...") && a != "" {
		t = a
	}
	if a := strings.TrimSpace(attr(n, "title")); a != "" && strings.HasPrefix(t, a) {
		t = a
	}
	if i := strings.Index(t, `">`); i > 0 { // 网页写坏了的标题
		t = t[:i]
	}
	if len([]rune(t)) < 8 || !s.All && !bidWord.MatchString(t) {
		return Rec{}, false
	}
	h := strings.TrimSpace(attr(n, "href"))
	loose := ""
	if s.Loose && (h == "" || strings.HasPrefix(h, "#") || strings.HasPrefix(strings.ToLower(h), "javascript:")) {
		h, loose = "", t
		for p, i := n, 0; p != nil && i < 4 && h == ""; p, i = p.Parent, i+1 { // 有的网站把网址写在整行上
			for _, k := range []string{"href", "data-href", "data-url"} {
				if v := attr(p, k); v != "" && !strings.HasPrefix(v, "#") && !strings.HasPrefix(strings.ToLower(v), "javascript:") {
					h, loose = v, ""
				}
			}
		}
	}
	u, err := base.Parse(h)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return Rec{}, false
	}
	if loose != "" { // 实在没有网址，就记下列表页，用标题区分
		u.Fragment = fmt.Sprintf("zb%x", sha1.Sum([]byte(loose)))[:14]
	}
	date := ""
	for p, i := n, 0; p != nil && i < 5 && date == ""; p, i = p.Parent, i+1 {
		if i > 0 && countLinks(p) > 1 {
			break
		}
		tx := text(p)
		if p != n { // 标题里的日期往往不是发布日期，优先看标题以外的文字
			tx = strings.Replace(tx, text(n), " ", 1)
		} else if n.FirstChild != nil && n.FirstChild == n.LastChild {
			continue
		}
		if m := fullDate.FindStringSubmatch(tx); m != nil {
			date = mkDate(m[1], m[2], m[3])
		} else if m := shortDate.FindStringSubmatch(tx); m != nil && p != n {
			if date = mkDate(today()[:4], m[1], m[2]); date > today() {
				y, _ := strconv.Atoi(today()[:4])
				date = mkDate(strconv.Itoa(y-1), m[1], m[2])
			}
		}
	}
	if date == "" {
		if m := urlDate.FindStringSubmatch(u.Path); m != nil {
			date = mkDate(m[1], m[2], m[3])
		}
	}
	if date == "" {
		return Rec{}, false
	}
	t = strings.TrimSpace(fullDate.ReplaceAllStringFunc(t, func(x string) string {
		if strings.HasSuffix(t, x) {
			return ""
		}
		return x
	}))
	if len([]rune(t)) < 8 {
		return Rec{}, false
	}
	g := titleGroup(t)
	biz := s.Biz
	if biz == "" {
		biz = "其他"
		if regexp.MustCompile(`采购|磋商|谈判|询价`).MatchString(t) {
			biz = "政府采购"
		} else if regexp.MustCompile(`工程|施工|监理|标段|勘察|设计`).MatchString(t) {
			biz = "工程建设"
		}
	}
	prov := s.Prov
	if prov == "" {
		prov = "自选网站"
	}
	return Rec{ID: fmt.Sprintf("w%x", sha1.Sum([]byte(u.String()))), URL: u.String(), Title: t, Date: date, Biz: biz,
		Group: g, Info: g, Prov: prov, City: s.City, Plat: s.Name, Src: s.Name, Sector: sectorOf(t), Owner: ownerOf("", t)}, true
}

func titleGroup(t string) string {
	switch {
	case resWord.MatchString(t):
		return "结果公示"
	case chgWord.MatchString(t):
		return "变更澄清"
	case regexp.MustCompile(`意向`).MatchString(t):
		return "采购意向"
	case regexp.MustCompile(`合同|验收`).MatchString(t):
		return "合同及其他"
	}
	return "招标公告"
}

var resWord = regexp.MustCompile(`中标|成交|结果|候选|中选|流标|废标|终止|定标`)
var chgWord = regexp.MustCompile(`更正|变更|澄清|答疑|延期|补遗|补充公告|暂停`)

// ---- 公告正文 ----

type Detail struct {
	HTML string `json:"html"`
	Orig string `json:"orig"`
	Time string `json:"time"`
}

func (c *Crawler) Detail(r Rec) (*Detail, error) {
	const pre = "https://www.ggzy.gov.cn"
	if !strings.HasPrefix(r.URL, pre+"/information/deal/html/a/") {
		c.mu.Lock()
		var z *Site
		for i := range c.cat.Sites {
			if s := c.cat.Sites[i]; s.Kind == "zcy" && strings.HasPrefix(r.URL, s.URL+"/") {
				z = &s
			}
		}
		c.mu.Unlock()
		if z != nil {
			return c.zcyDetail(*z, r)
		}
		return c.pageDetail(r)
	}
	b, err := c.get(baseURL + strings.Replace(strings.TrimPrefix(r.URL, pre), "/html/a/", "/html/b/", 1))
	if err != nil {
		return nil, err
	}
	return parseDetail(b)
}

func parseDetail(b []byte) (*Detail, error) {
	doc, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	d := &Detail{}
	var body *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if attr(n, "id") == "mycontent" && body == nil {
				body = n
			}
			if strings.Contains(attr(n, "class"), "detail_url") && d.Orig == "" {
				for k := n.FirstChild; k != nil; k = k.NextSibling {
					if h := attr(k, "href"); strings.HasPrefix(h, "http") {
						d.Orig = h
					}
				}
			}
			if n.Data == "p" && d.Time == "" && strings.Contains(attr(n, "class"), "p_o") {
				if m := regexp.MustCompile(`20\d\d-\d\d-\d\d \d\d:\d\d`).FindString(text(n)); m != "" {
					d.Time = m
				}
			}
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			walk(k)
		}
	}
	walk(doc)
	if body == nil || text(body) == "" {
		return nil, errors.New("官网没有提供这条公告的正文，请打开网页查看")
	}
	var sb strings.Builder
	clean(&sb, body)
	d.HTML = sb.String()
	return d, nil
}

func cleanHTML(h string) (string, error) {
	doc, err := html.Parse(strings.NewReader(h))
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	clean(&sb, doc)
	return sb.String(), nil
}

// pageDetail 从普通网页里找出正文：文字多、链接文字少的那一块。
func (c *Crawler) pageDetail(r Rec) (*Detail, error) {
	if strings.Contains(r.URL, "#zb") {
		return nil, errors.New("这条公告在官网上没有单独的网址，请打开原网页查看")
	}
	if c.loginSite(r.URL) != "" {
		return nil, errors.New("这个网站登录后才能看正文，请点上面的“打开原网页”，会用软件里已经登录的窗口打开")
	}
	p, err := c.fetchPage(r.URL)
	if err != nil {
		return nil, err
	}
	n := mainNode(p.doc)
	if n == nil {
		return nil, errors.New("没有识别出正文，请打开原网页查看")
	}
	var sb strings.Builder
	clean(&sb, n)
	return &Detail{HTML: sb.String()}, nil
}

func mainNode(doc *html.Node) *html.Node {
	size := map[*html.Node]int{}
	var walk func(*html.Node, bool) int
	walk = func(n *html.Node, link bool) int {
		if n.Type == html.TextNode {
			if link {
				return 0
			}
			return len([]rune(strings.Join(strings.Fields(n.Data), "")))
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript", "head", "select", "nav", "footer":
				return 0
			case "a":
				link = true
			}
		}
		t := 0
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			t += walk(k, link)
		}
		size[n] = t
		return t
	}
	total := walk(doc, false)
	if total < 40 {
		return nil
	}
	best := doc
	for { // 一直往里走，直到没有哪个子块还占大部分文字
		var next *html.Node
		for k := best.FirstChild; k != nil; k = k.NextSibling {
			if size[k]*10 >= size[best]*7 && size[k]*2 >= total {
				next = k
			}
		}
		if next == nil || next.Data == "p" || next.Data == "table" || next.Data == "span" {
			return best
		}
		best = next
	}
}

var okTag = map[string]bool{"p": true, "div": true, "table": true, "tbody": true, "thead": true, "tr": true, "td": true, "th": true, "br": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "ul": true, "ol": true, "li": true, "b": true, "strong": true, "u": true, "a": true, "sup": true, "sub": true}

// clean 只保留白名单标签，去掉脚本、样式和隐藏内容。
func clean(sb *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		sb.WriteString(html.EscapeString(n.Data))
		return
	case html.ElementNode:
		switch n.Data {
		case "script", "style", "iframe", "object", "embed", "form", "input", "button", "img", "svg", "noscript", "template", "head", "title", "textarea", "select":
			return
		}
		if strings.Contains(strings.ReplaceAll(strings.ToLower(attr(n, "style")), " ", ""), "display:none") {
			return
		}
	default:
		if n.Type != html.DocumentNode {
			return
		}
	}
	tag := ""
	if n.Type == html.ElementNode && okTag[n.Data] {
		tag = n.Data
		sb.WriteString("<" + tag)
		if tag == "a" {
			if h := attr(n, "href"); strings.HasPrefix(h, "http://") || strings.HasPrefix(h, "https://") {
				sb.WriteString(` href="` + html.EscapeString(h) + `"`)
			}
		}
		if tag == "td" || tag == "th" {
			for _, k := range []string{"colspan", "rowspan"} {
				if v, err := strconv.Atoi(attr(n, k)); err == nil && v > 1 && v < 100 {
					sb.WriteString(fmt.Sprintf(` %s="%d"`, k, v))
				}
			}
		}
		sb.WriteString(">")
	}
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		clean(sb, k)
	}
	if tag != "" && tag != "br" {
		sb.WriteString("</" + tag + ">")
	}
}
