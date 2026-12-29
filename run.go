package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Ask 是要用户自己动手的网站：弹出网页，用户输验证码、点查询，软件把显示出来的列表收下来。
type Ask struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Login bool   `json:"login"`
}

func (s Site) pageURL() string {
	if s.Page != "" {
		return s.Page
	}
	return strings.ReplaceAll(s.URL, "{page}", "1")
}

// run 先同时采平台和各地官网，最后再处理要用户动手的网站。
func (c *Crawler) run(stop, wake chan struct{}) {
	var wg sync.WaitGroup
	wg.Add(1 + siteWorkers)
	go func() { defer wg.Done(); c.loop(stop, wake) }()
	for i := 0; i < siteWorkers; i++ {
		go func() { defer wg.Done(); c.siteLoop(stop) }()
	}
	wg.Wait()
	if !c.askLoop(stop) {
		return
	}
	c.set(stop, func(j *Job) {
		c.running = false
		if len(j.Queue) > 0 { // 平台那边中途停了
			j.State, j.Msg = "paused", j.MainErr
		} else {
			j.State, j.Msg = "done", "全部采集完成"
		}
		c.save()
	})
}

func (c *Crawler) siteLoop(stop chan struct{}) {
	for {
		var s Site
		var p Params
		state := 0 // 0 没有了；1 有；2 剩下的都有人在采
		if !c.set(stop, func(j *Job) {
			p = j.P
			for i := len(j.Sites) - 1; i >= 0; i-- {
				id := j.Sites[i]
				if c.busy[id] != "" {
					state = max(state, 2)
					continue
				}
				x := c.site(id)
				h := host(x.URL)
				if x.URL == "" {
					h = id
				}
				dup := false
				for _, b := range c.busy {
					dup = dup || b == h
				}
				if dup {
					state = 2
					continue
				}
				s, state = x, 1
				s.ID = id
				c.busy[id] = h
				break
			}
		}) || state == 0 {
			return
		}
		if state == 2 {
			if !c.wait(stop, c.unitDur) {
				return
			}
			continue
		}
		var seen, added int
		var err error
		if s.URL != "" && s.Kind != "page" && !s.Login {
			seen, added, err = c.runSite(stop, s, p)
		}
		c.set(stop, func(j *Job) {
			delete(c.busy, s.ID)
			j.Seen += seen
			j.Added += added
			if errors.Is(err, errStopped) {
				return
			}
			for i := len(j.Sites) - 1; i >= 0; i-- {
				if j.Sites[i] == s.ID {
					j.Sites = append(j.Sites[:i], j.Sites[i+1:]...)
					break
				}
			}
			if login := s.Login || errors.Is(err, errLogin); s.Kind == "page" || login || errors.Is(err, errCaptcha) {
				if p.Page != "skip" {
					j.Asks = append(j.Asks, Ask{s.ID, s.Name, s.pageURL(), login})
				}
			} else if seen > 0 {
				j.SitesHit++
			}
			c.saveLazy()
		})
	}
}

func host(u string) string {
	p, err := url.Parse(strings.ReplaceAll(u, "{page}", "1"))
	if err != nil {
		return u
	}
	return strings.ToLower(p.Hostname())
}

// askLoop 逐个请用户处理；网站连页面都打不开的直接跳过。返回 false 表示被暂停。
func (c *Crawler) askLoop(stop chan struct{}) bool {
	for {
		var a Ask
		n := 0
		if !c.set(stop, func(j *Job) {
			if n = len(j.Asks); n > 0 {
				a = j.Asks[0]
				j.State, j.Msg = "running", ""
			}
		}) {
			return false
		}
		if n == 0 {
			return true
		}
		_, err := c.fetchPage(a.URL)
		var se *statusErr
		if err == nil || a.Login && errors.As(err, &se) { // 没登录时返回 401、403 是正常的
			if !c.set(stop, func(j *Job) { j.State, j.Msg = "page", a.Name; c.save() }) {
				return false
			}
			if !c.askOne(stop, a) {
				return false
			}
		}
		if !c.set(stop, func(j *Job) {
			if len(j.Asks) > 0 && j.Asks[0].ID == a.ID {
				j.Asks = j.Asks[1:]
			}
			c.save()
		}) {
			return false
		}
	}
}

func (c *Crawler) askOne(stop chan struct{}, a Ask) bool {
	var closed <-chan struct{}
	for {
		select {
		case <-stop:
			c.closePage()
			return false
		case <-closed: // 用户关掉了网页，算这个网站处理完了
			return true
		case act := <-c.act:
			switch act {
			case "open":
				ch, err := c.OpenPage(a.ID)
				if err != nil {
					c.set(stop, func(j *Job) { j.Warns = append(j.Warns, a.Name+"："+err.Error()) })
					return true
				}
				closed = ch
			case "skip":
				c.closePage()
				return true
			case "skipall":
				c.closePage()
				return c.set(stop, func(j *Job) { j.Asks = nil })
			}
		}
	}
}

// Act 是用户对弹窗的选择。
func (c *Crawler) Act(s string) {
	select {
	case c.act <- s:
	default:
	}
}

// OpenPage 在单独的窗口打开官网，由用户操作，软件收下显示出来的公告。
func (c *Crawler) OpenPage(id string) (<-chan struct{}, error) { return c.openPageAt(id, "") }

// openPageAt 的 view 不为空时，只是用已登录的窗口看那一条公告。
func (c *Crawler) openPageAt(id, view string) (<-chan struct{}, error) {
	c.mu.Lock()
	s := c.site(id)
	po := pageOpen{Site: id, Name: s.Name, URL: s.pageURL(), Login: s.Login, API: c.api, Token: c.tok, Dir: c.dir}
	for _, x := range c.sites {
		po.Slow = po.Slow || x.ID == id
	}
	if c.job != nil && c.job.State == "page" && len(c.job.Asks) > 0 && c.job.Asks[0].ID == id && c.job.Asks[0].Login {
		po.Login = true
	}
	po.Home = po.URL
	if view != "" {
		po.URL, po.View = view, true
	}
	other := c.job != nil && c.job.State == "page" && len(c.job.Asks) > 0 && (c.job.Asks[0].ID != id || view != "")
	c.mu.Unlock()
	if s.URL == "" {
		return nil, errors.New("目录里没有这个网站")
	}
	if other {
		return nil, errors.New("正在等您处理弹出的网页，先处理完或跳过，再打开别的网站")
	}
	c.closePage()
	ch, cl, err := openPage(po)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.pageClose = cl
	c.mu.Unlock()
	return ch, nil
}

func (c *Crawler) closePage() {
	c.mu.Lock()
	f := c.pageClose
	c.pageClose = nil
	c.mu.Unlock()
	if f != nil {
		f()
	}
}

type pageOpen struct {
	Site, Name, URL, Home, API, Token, Dir string
	Login, Slow, View                      bool
}

// cfg 是交给网页工具栏的设置。
func (p pageOpen) cfg() string {
	b, _ := json.Marshal(map[string]any{"name": p.Name, "home": p.Home, "login": p.Login, "slow": p.Slow, "view": p.View})
	return string(b)
}

// loginSite 找出这个网址属于哪个要登录的网站。
func (c *Crawler) loginSite(u string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.sites {
		if h := host(s.URL); s.Login && h != "" && h == host(u) {
			return s.ID
		}
	}
	return ""
}

type grabResult struct {
	Found int  `json:"found"`
	Added int  `json:"added"`
	Done  bool `json:"done"` // 已经翻到时间范围之前
}

// Grab 收下弹出网页里显示的公告。
func (c *Crawler) Grab(id, at, htm string) (*grabResult, error) {
	u, err := url.Parse(at)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("网址无效")
	}
	c.mu.Lock()
	s := c.site(id)
	from, to, reg := "", "9999", Params{}
	if c.job != nil && c.job.State == "page" && len(c.job.Asks) > 0 && c.job.Asks[0].ID == id {
		from, to, reg = c.job.P.From, c.job.P.To, c.job.P
	}
	c.mu.Unlock()
	if s.URL == "" {
		return nil, errors.New("目录里没有这个网站")
	}
	s.Loose = true
	rs, err := parseList([]byte(htm), u, s)
	if err != nil {
		return nil, err
	}
	g := &grabResult{Found: len(rs), Done: len(rs) > 0 && rs[len(rs)-1].Date < from}
	k := rs[:0]
	for _, r := range rs {
		if r.Date >= from && r.Date <= to {
			k = append(k, r)
		}
	}
	k = reg.inCats(reg.inRegion(k))
	if g.Added, err = c.st.Add(k); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.job != nil && c.job.State == "page" {
		c.job.Seen += len(k)
		c.job.Added += g.Added
	}
	c.mu.Unlock()
	return g, nil
}

func (c *Crawler) saveLazy() { // 需持锁；网站多，隔几秒写一次就够
	if time.Since(c.saved) > 3*time.Second {
		c.save()
	}
}
