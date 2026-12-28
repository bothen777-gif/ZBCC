package main

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// Site 用户自己添加的官网列表页。网址里可写 {page} 表示页码。
type Site struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	Biz  string `json:"biz"`
}

func (c *Crawler) site(id string) Site {
	for _, s := range c.sites {
		if s.ID == id {
			return s
		}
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

func (c *Crawler) crawlSite(u Unit) ([]Rec, bool, error) {
	c.mu.Lock()
	s := c.site(u.Site)
	c.mu.Unlock()
	if s.URL == "" {
		return nil, false, nil
	}
	rs, err := c.fetchSite(s, u.Page)
	if err != nil {
		if u.Page > 1 { // 翻过末页
			return nil, false, nil
		}
		return nil, false, err
	}
	if u.Page == 1 && len(rs) == 0 {
		return nil, false, errors.New("这个页面没有识别到带日期的招标链接")
	}
	var out []Rec
	oldest, fresh := "9999", false
	for _, r := range rs {
		if r.Date < oldest {
			oldest = r.Date
		}
		if _, ok := c.st.Get(r.ID); !ok {
			fresh = true
		}
		if r.Date >= u.From && r.Date <= u.To {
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

func (c *Crawler) fetchSite(s Site, page int) ([]Rec, error) {
	req, err := http.NewRequest("GET", strings.ReplaceAll(s.URL, "{page}", strconv.Itoa(page)), nil)
	if err != nil {
		return nil, err
	}
	b, h, err := c.do(req)
	if err != nil {
		return nil, err
	}
	rd, err := charset.NewReader(bytes.NewReader(b), h.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	b, err = io.ReadAll(rd)
	if err != nil {
		return nil, err
	}
	return parseList(b, req.URL, s)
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
	return out, nil
}

func linkRec(n *html.Node, base *url.URL, s Site) (Rec, bool) {
	t := text(n)
	if a := strings.TrimSpace(attr(n, "title")); len(a) > len(t) || strings.Contains(t, "...") && a != "" {
		t = a
	}
	if len([]rune(t)) < 8 || !bidWord.MatchString(t) {
		return Rec{}, false
	}
	u, err := base.Parse(strings.TrimSpace(attr(n, "href")))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return Rec{}, false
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
	g := "招标公告"
	switch {
	case regexp.MustCompile(`中标|成交|结果|候选人|流标|废标|终止`).MatchString(t):
		g = "结果公示"
	case regexp.MustCompile(`更正|变更|澄清|答疑|延期|补遗`).MatchString(t):
		g = "变更澄清"
	case regexp.MustCompile(`合同|意向`).MatchString(t):
		g = "合同及其他"
	}
	biz := s.Biz
	if biz == "" {
		biz = "其他"
		if regexp.MustCompile(`采购|磋商|谈判|询价`).MatchString(t) {
			biz = "政府采购"
		} else if regexp.MustCompile(`工程|施工|监理|标段|勘察|设计`).MatchString(t) {
			biz = "工程建设"
		}
	}
	return Rec{ID: fmt.Sprintf("w%x", sha1.Sum([]byte(u.String()))), URL: u.String(), Title: t, Date: date, Biz: biz,
		Group: g, Info: g, Prov: "自选网站", Plat: s.Name, Src: "自选网站", Sector: sectorOf(t)}, true
}

// ---- 公告正文 ----

type Detail struct {
	HTML string `json:"html"`
	Orig string `json:"orig"`
	Time string `json:"time"`
}

func (c *Crawler) Detail(r Rec) (*Detail, error) {
	const pre = "https://www.ggzy.gov.cn"
	if !strings.HasPrefix(r.URL, pre+"/information/deal/html/a/") {
		return nil, errors.New("这条来自自选网站，请打开原网页查看正文")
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
