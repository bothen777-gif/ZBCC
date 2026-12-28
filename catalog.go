package main

import (
	"bytes"
	"crypto/sha1"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed catalog.json
var catalogJSON []byte

//go:embed portals.tsv
var portalsTSV []byte

var updateURL = "https://raw.githubusercontent.com/bothen777-gif/zhaobiao-caiji/main/"

// parsePortals 读省市县政府和部门的官网名单，第一行是版本号。
func parsePortals(b []byte) (int, []Site) {
	l := strings.Split(string(b), "\n")
	v, _ := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(l[0]), "#"))
	var out []Site
	for _, x := range l[1:] {
		f := strings.Split(strings.TrimRight(x, "\r"), "\t")
		if len(f) != 6 || !strings.HasPrefix(f[5], "http://") && !strings.HasPrefix(f[5], "https://") {
			continue
		}
		out = append(out, Site{ID: fmt.Sprintf("p%x", sha1.Sum([]byte(f[5])))[:11], Prov: f[0], City: f[1], Level: f[2], Name: f[3], Dept: f[4], URL: f[5], Kind: "auto"})
	}
	return v, out
}

type Catalog struct {
	Version int    `json:"version"`
	Sites   []Site `json:"sites"`
}

func parseCatalog(b []byte) (*Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, s := range c.Sites {
		u, err := url.Parse(s.URL)
		if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || s.ID == "" || s.Name == "" || seen[s.ID] {
			return nil, fmt.Errorf("目录里“%s”的格式不对", s.Name)
		}
		if s.Kind != "html" && s.Kind != "zcy" && s.Kind != "page" && s.Kind != "auto" {
			return nil, fmt.Errorf("目录里“%s”需要新版软件", s.Name)
		}
		seen[s.ID] = true
		for _, l := range s.Pages {
			for _, p := range l {
				if !strings.HasPrefix(p, "https://") && !strings.HasPrefix(p, "http://") {
					return nil, fmt.Errorf("目录里“%s”的网址不对", s.Name)
				}
			}
		}
	}
	return &c, nil
}

func (c *Crawler) loadCatalog() {
	c.cat, _ = parseCatalog(catalogJSON)
	if b, err := os.ReadFile(c.dir + "/catalog.json"); err == nil {
		if n, err := parseCatalog(b); err == nil && n.Version > c.cat.Version {
			c.cat = n
		}
	}
	v, ps := parsePortals(portalsTSV)
	if b, err := os.ReadFile(c.dir + "/portals.tsv"); err == nil {
		if n, x := parsePortals(b); n > v && len(x) > 0 {
			v, ps = n, x
		}
	}
	c.portalVer = v
	c.setSites(ps)
}

func (c *Crawler) setSites(portals []Site) {
	k := c.cat.Sites[:0:0]
	c.byID = map[string]Site{}
	for _, s := range append(append(k, c.cat.Sites...), portals...) {
		if s.City == "" && s.Kind != "auto" && s.Level != "省" {
			s.City = cityOf(s.Prov, s.Name)
		}
		if _, ok := c.byID[s.ID]; !ok && (s.Kind != "auto" || s.ID != "") {
			c.byID[s.ID] = s
			k = append(k, s)
		}
	}
	c.all = k
}

// UpdateCatalog 从软件的公开仓库取更新的目录，不用重装就能多出新网站。
func (c *Crawler) UpdateCatalog() (string, error) {
	b1, err := c.get(updateURL + "catalog.json")
	if err != nil {
		return "", errors.New("连不上更新地址，先用现有目录")
	}
	b2, err := c.get(updateURL + "portals.tsv")
	if err != nil {
		return "", errors.New("连不上更新地址，先用现有目录")
	}
	n, err := parseCatalog(b1)
	if err != nil {
		return "", err
	}
	v, ps := parsePortals(b2)
	c.mu.Lock()
	defer c.mu.Unlock()
	if n.Version <= c.cat.Version && v <= c.portalVer {
		return "目录已经是最新的", nil
	}
	old := len(c.all)
	if n.Version > c.cat.Version {
		if err := os.WriteFile(c.dir+"/catalog.json", b1, 0o644); err != nil {
			return "", err
		}
	}
	if v > c.portalVer && len(ps) > 0 {
		if err := os.WriteFile(c.dir+"/portals.tsv", b2, 0o644); err != nil {
			return "", err
		}
	}
	c.loadCatalog()
	return fmt.Sprintf("目录已更新，现在有 %d 个网站，增加 %d 个", len(c.all), max(len(c.all)-old, 0)), nil
}

const zcyCap = 9000

var errCaptcha = errors.New("网站要求验证码或提示访问频繁")

type zcyItem struct {
	ArticleID    string
	Title        string
	PathName     string
	DistrictName string
	ProjectName  string
	PublishDate  int64
}

// zcyPage 读取“政采云”类平台的一页（每页 100 条）。
func (c *Crawler) zcyPage(s Site, u Unit) ([]Rec, int, error) {
	body, _ := json.Marshal(map[string]any{"pageNo": u.Page, "pageSize": 100, "categoryCode": u.Stage, "publishDateBegin": u.From, "publishDateEnd": u.To})
	req, err := http.NewRequest("POST", s.URL+"/portal/category", bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("Referer", s.URL+"/site/category?parentId="+s.PID)
	b, _, err := c.do(req)
	var se *statusErr
	if errors.As(err, &se) && se.code == 429 {
		return nil, 0, errCaptcha
	}
	if err != nil {
		return nil, 0, err
	}
	var r struct {
		Success bool
		Code    string
		Result  json.RawMessage
	}
	if json.Unmarshal(b, &r) != nil {
		return nil, 0, errors.New("网站返回的不是数据")
	}
	if r.Code == "NEED_CAPTCHA" {
		return nil, 0, errCaptcha
	}
	var q struct {
		Data struct {
			Total int
			Data  []zcyItem
		}
	}
	if !r.Success || json.Unmarshal(r.Result, &q) != nil {
		return nil, 0, errors.New("网站返回了错误")
	}
	var out []Rec
	for _, x := range q.Data.Data {
		t := strings.Join(strings.Fields(x.Title), " ")
		if t == "" || x.ArticleID == "" {
			continue
		}
		if x.ProjectName != "" && u.Group == "I" && !strings.Contains(t, x.ProjectName) {
			t += "：" + x.ProjectName // 意向公告标题里只有单位和月份，补上项目名才看得懂
		}
		g, biz := groupName(u.Group), "政府采购"
		if u.Group == "N" {
			g, biz = titleGroup(t), "其他"
		}
		pl := s.Name
		if x.DistrictName != "" && x.DistrictName != s.Prov {
			pl = x.DistrictName + " · " + pl
		}
		out = append(out, Rec{ID: s.ID + ":" + x.ArticleID, URL: s.URL + "/site/detail?parentId=" + s.PID + "&articleId=" + url.QueryEscape(x.ArticleID),
			Title: t, Date: time.UnixMilli(x.PublishDate).In(cst).Format("2006-01-02"), Biz: biz, Group: g, Info: x.PathName,
			Prov: s.Prov, Plat: pl, Src: s.Name, Sector: sectorOf(t), Owner: ownerOf("", t)})
	}
	return out, q.Data.Total, nil
}

func (c *Crawler) zcyDetail(s Site, r Rec) (*Detail, error) {
	u, err := url.Parse(r.URL)
	if err != nil {
		return nil, err
	}
	b, err := c.get(s.URL + "/portal/detail?" + url.Values{"articleId": {u.Query().Get("articleId")}, "parentId": {s.PID}}.Encode())
	if err != nil {
		return nil, err
	}
	var d struct {
		Code   string
		Result struct {
			Data struct {
				Content     string
				PublishDate int64
			}
		}
	}
	if json.Unmarshal(b, &d) != nil || d.Result.Data.Content == "" {
		if d.Code == "NEED_CAPTCHA" {
			return nil, errors.New("网站要求验证码，请打开原网页查看")
		}
		return nil, errors.New("网站没有返回正文，请打开原网页查看")
	}
	x, err := cleanHTML(d.Result.Data.Content)
	return &Detail{HTML: x, Time: time.UnixMilli(d.Result.Data.PublishDate).In(cst).Format("2006-01-02 15:04")}, err
}

// ---- 采购单位类型与去重 ----

var agency = regexp.MustCompile(`公司\s*关于`)
var corp = regexp.MustCompile(`有限(?:责任)?公司|集团|股份公司`)
var tailBracket = regexp.MustCompile(`[\[【(（][^\[\]【】()（）]*(?:公司|中心)[\]】)）]\s*$`)

// ownerOf 判断采购单位是政府还是国企。央企、国资委来源直接算国企，其余按标题识别。
func ownerOf(src, title string) string {
	if src == "2" || src == "5" {
		return "国有企业"
	}
	t := tailBracket.ReplaceAllString(title, "")
	if !agency.MatchString(t) && corp.MatchString(t) {
		return "国有企业"
	}
	return "政府"
}

var agencyPrefix = regexp.MustCompile(`^.{0,40}?公司\s*关于|^关于`)
var notWord = regexp.MustCompile(`[^\p{Han}A-Za-z0-9]+|的`)

// titleKey 是跨网站比对用的标题：去掉代理公司、标点和虚词。
func titleKey(t string) string {
	t = tailBracket.ReplaceAllString(t, "")
	t = agencyPrefix.ReplaceAllString(t, "")
	t = strings.ToLower(notWord.ReplaceAllString(t, ""))
	if len([]rune(t)) < 12 {
		return ""
	}
	return t
}
