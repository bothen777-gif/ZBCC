package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

var baseURL = "https://www.ggzy.gov.cn"

const siteCap = 1000 // 平台单次查询最多给出 1000 条（50 页）

type KV struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var srcNames = map[string]string{"1": "地方公共资源交易平台", "2": "央企招投标", "6": "商务部", "3": "财政部", "4": "自然资源部", "5": "国资委"}

var bizNames = []KV{{"01", "工程建设"}, {"02", "政府采购"}, {"03", "土地使用权"}, {"04", "矿业权"}, {"05", "国有产权"}, {"21", "碳排放权"}, {"22", "排污权"}, {"23", "药品采购"}, {"24", "二类疫苗"}, {"25", "林权"}, {"90", "其他"}}

var bizOf = func() map[string]string {
	m := map[string]string{}
	for _, b := range bizNames {
		m[b.ID] = b.Name
	}
	return m
}()

// 各来源支持的业务类型
var srcBiz = map[string][]string{
	"1": {"01", "02", "03", "04", "05", "21", "22", "23", "24", "25", "90"},
	"2": {"01"}, "6": {"01"}, "3": {"02"}, "4": {"03", "04"}, "5": {"05"},
}

var groups = []KV{{"T", "招标公告"}, {"C", "变更澄清"}, {"R", "结果公示"}, {"I", "采购意向"}, {"K", "合同及其他"}, {"O", "开标记录"}}

func groupName(g string) string {
	for _, x := range groups {
		if x.ID == g {
			return x.Name
		}
	}
	return "合同及其他"
}

var stageGroup = map[string]string{
	"0101": "T", "0102": "O", "0104": "R", "0105": "C",
	"0201": "T", "0202": "R", "0203": "K", "0204": "C",
	"0301": "T", "0302": "R",
	"0401": "T", "0402": "R", "0403": "K", "0404": "K",
	"0501": "T", "0502": "R",
	"2101": "T", "2102": "R", "2201": "T", "2202": "R",
	"2302": "T", "2303": "K", "2304": "C", "2402": "T", "2403": "K", "2404": "C",
	"2501": "T", "2502": "R", "9001": "T", "9002": "R",
}

// 部委来源只有部分信息类型
var srcStages = map[string][]string{"6": {"0101", "0104"}, "3": {"0201", "0203"}, "4": {"0301", "0302", "0401", "0402"}}

var provinces = []KV{{"110000", "北京"}, {"120000", "天津"}, {"130000", "河北"}, {"140000", "山西"}, {"150000", "内蒙古"}, {"210000", "辽宁"}, {"220000", "吉林"}, {"230000", "黑龙江"}, {"310000", "上海"}, {"320000", "江苏"}, {"330000", "浙江"}, {"340000", "安徽"}, {"350000", "福建"}, {"360000", "江西"}, {"370000", "山东"}, {"410000", "河南"}, {"420000", "湖北"}, {"430000", "湖南"}, {"440000", "广东"}, {"450000", "广西"}, {"460000", "海南"}, {"500000", "重庆"}, {"510000", "四川"}, {"520000", "贵州"}, {"530000", "云南"}, {"540000", "西藏"}, {"610000", "陕西"}, {"620000", "甘肃"}, {"630000", "青海"}, {"640000", "宁夏"}, {"650000", "新疆"}, {"660000", "兵团"}}

// 行业：按标题关键词识别，从上到下先中先得
var sectors = []struct {
	Name string
	Re   *regexp.Regexp
}{
	{"工程监理", regexp.MustCompile(`监理`)},
	{"勘察设计", regexp.MustCompile(`勘察|勘测|设计(?:服务|招标|项目|采购|单位|（|\(|$)|方案设计|施工图|可行性研究|可研|规划编制|测绘`)},
	{"造价咨询", regexp.MustCompile(`造价|审计|咨询|评估|结算审核|代理机构|全过程`)},
	{"信息化", regexp.MustCompile(`信息化|软件|系统(?:集成|建设|开发|运维|升级|平台)|信息系统|智慧|数字化|数据|网络|服务器|云平台|云服务|机房|监控|通信|智能化|计算机|电脑`)},
	{"医疗卫生", regexp.MustCompile(`医疗|医院|医用|药品|疫苗|试剂|卫生院|卫生室|耗材|康复|体检|CT|核磁|超声|手术`)},
	{"水利水务", regexp.MustCompile(`水利|水库|河道|灌区|灌溉|堤防|防洪|泵站|供水|水厂|河湖|水土保持|除险加固|排涝`)},
	{"公路交通", regexp.MustCompile(`公路|高速|国道|省道|县道|乡道|桥梁|大桥|隧道|铁路|轨道|地铁|机场|港口|码头|航道|交通|养护|硬化路|通村`)},
	{"电力能源", regexp.MustCompile(`电力|光伏|风电|变电|输电|配电|电网|储能|充电|发电|电厂|燃气|热力|供热|供暖|石油|天然气|煤矿|煤炭|电缆|锅炉`)},
	{"市政环保", regexp.MustCompile(`市政|道路|污水|雨污|管网|管道|排水|路灯|垃圾|环卫|环境|环保|生态|绿化|园林|公园|照明|停车场|清扫`)},
	{"农林牧渔", regexp.MustCompile(`农田|农业|农村|乡村|种植|养殖|林业|造林|森林|林木|畜牧|渔业|饲料|种子|化肥|农机|村`)},
	{"物业后勤", regexp.MustCompile(`物业|保洁|保安|安保|食堂|餐饮|食材|配送|后勤|劳务|洗涤|租赁|维保`)},
	{"教育文体", regexp.MustCompile(`学校|学院|大学|中学|小学|幼儿园|教育|教学|实训|图书|体育|文化|博物馆|旅游`)},
	{"房屋建筑", regexp.MustCompile(`房屋|住宅|安置|小区|厂房|楼|装修|装饰|改造|建筑|棚户|公寓|幕墙|电梯|施工|总承包|EPC|建设项目|工程`)},
	{"设备物资", regexp.MustCompile(`设备|采购|物资|材料|车辆|仪器|家具|钢材|备件|工具`)},
}

func sectorOf(t string) string {
	for _, s := range sectors {
		if s.Re.MatchString(t) {
			return s.Name
		}
	}
	return "其他"
}

func sectorNames() (o []string) {
	for _, s := range sectors {
		o = append(o, s.Name)
	}
	return append(o, "其他")
}

var cst = time.FixedZone("CST", 8*3600)

func today() string { return time.Now().In(cst).Format("2006-01-02") }

func addDays(d string, n int) string {
	t, err := time.ParseInLocation("2006-01-02", d, cst)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

func daysBetween(a, b string) int {
	x, _ := time.Parse("2006-01-02", a)
	y, _ := time.Parse("2006-01-02", b)
	return int(y.Sub(x).Hours() / 24)
}

type Params struct {
	From   string   `json:"from"`
	To     string   `json:"to"`
	Srcs   []string `json:"srcs"`
	Biz    []string `json:"biz"`
	Works  []string `json:"works"` // 工程建设里要哪几类
	Groups []string `json:"groups"`
	Provs  []string `json:"provs"`
	Cities []string `json:"cities"` // “省/市”；省和市都不选就是全国
	Sites  []string `json:"sites"`
	Delay  int      `json:"delay"` // 秒
	Page   string   `json:"page"`  // 遇到要验证码的官网：ask 弹出网页，skip 跳过
}

// Unit 一个查询单元。结果超过平台上限时自动拆成更小的单元。
type Unit struct {
	Src, Biz, Stage, From, To  string
	Prov, City, Plat, PlatName string
	Site                       string
	Group                      string
	Groups                     []string
	CityName                   string // 按市采时的市名，查询前换成平台的编号
	CityOK                     bool
	Page                       int
	NoSplit                    bool
}

type Job struct {
	P         Params    `json:"p"`
	Queue     []Unit    `json:"queue"` // 末尾先执行
	Done      int       `json:"done"`
	Pages     int       `json:"pages"`
	Seen      int       `json:"seen"`
	Added     int       `json:"added"`
	State     string    `json:"state"` // running paused captcha waiting done
	Msg       string    `json:"msg"`
	Current   string    `json:"current"`
	Page      int       `json:"page"`
	PageTotal int       `json:"pageTotal"`
	Started   time.Time `json:"started"`
	Warns     []string  `json:"warns"`
	MainErr   string    `json:"mainErr"`
	Sites     []string  `json:"sites"` // 还没采的官网，末尾先采
	SiteTotal int       `json:"siteTotal"`
	SitesHit  int       `json:"sitesHit"`
	Asks      []Ask     `json:"asks"`
	Full      bool      `json:"full"` // 免费条数用完而停下
}

type Crawler struct {
	mu        sync.Mutex
	st        *Store
	dir       string
	hc        *http.Client
	job       *Job
	running   bool
	stop      chan struct{}
	wake      chan struct{}
	capTok    string
	capImg    string
	pass      string
	sites     []Site
	cat       *Catalog
	all       []Site // 目录里的全部网站
	portalVer int
	cities    map[string][]KV
	plats     []KV
	areaOK    bool
	unitDur   time.Duration // 测试时可缩短

	hs        *http.Client // 采各地官网用，超时短一些
	byID      map[string]Site
	cols      map[string]Cols
	busy      map[string]string
	act       chan string
	pageClose func()
	skipMain  bool
	saved     time.Time
	api, tok  string
}

func newCrawler(st *Store, dir string) *Crawler {
	jar, _ := cookiejar.New(nil)
	c := &Crawler{st: st, dir: dir, unitDur: time.Second,
		hc: &http.Client{Timeout: 45 * time.Second, Jar: jar, Transport: &http.Transport{Proxy: sysProxy, TLSClientConfig: tlsConfig(), MaxIdleConns: 4, IdleConnTimeout: 60 * time.Second, TLSHandshakeTimeout: 20 * time.Second}}}
	c.hs = &http.Client{Timeout: 25 * time.Second, Jar: jar, Transport: &http.Transport{Proxy: sysProxy, TLSClientConfig: tlsConfig(), MaxIdleConns: 40, IdleConnTimeout: 40 * time.Second, TLSHandshakeTimeout: 12 * time.Second}}
	c.cols, c.act = map[string]Cols{}, make(chan string, 1)
	if b, err := os.ReadFile(dir + "/cols.json"); err == nil {
		json.Unmarshal(b, &c.cols)
	}
	c.loadCatalog()
	if b, err := os.ReadFile(dir + "/sites.json"); err == nil {
		json.Unmarshal(b, &c.sites)
	}
	if b, err := os.ReadFile(dir + "/job.json"); err == nil {
		var j Job
		if json.Unmarshal(b, &j) == nil && j.State != "" {
			if j.State != "done" {
				j.State, j.Msg = "paused", "上次还没采完，点“继续”接着采"
			}
			c.job = &j
		}
	}
	return c
}

func writeFile(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err = os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (c *Crawler) save() { // 需持锁
	if c.job != nil {
		if err := writeFile(c.dir+"/job.json", c.job); err != nil {
			c.job.Msg = "进度保存失败：" + err.Error()
		}
		writeFile(c.dir+"/cols.json", c.cols)
		c.saved = time.Now()
	}
}

func (c *Crawler) buildQueue(p Params) []Unit {
	var q []Unit
	bz, gp := set(p.Biz), set(p.Groups)
	for _, w := range p.Works[:min(len(p.Works), len(workNames))] {
		if len(bz) > 0 && (w == "工程施工" || w == "勘察设计" || w == "工程监理" || w == "设计施工总承包") {
			bz["02"] = true // 工程类项目也常走政府采购，一起查，收的时候只留所选的类
		}
	}
	for _, src := range p.Srcs {
		for _, b := range srcBiz[src] {
			if len(bz) > 0 && !bz[b] {
				continue
			}
			for _, sfx := range []string{"01", "02", "03", "04", "05"} {
				stg := b + sfx
				g := stageGroup[stg]
				if g == "" || len(gp) > 0 && !gp[g] {
					continue
				}
				if a := srcStages[src]; a != nil && !set(a)[stg] {
					continue
				}
				u := Unit{Src: src, Biz: b, Stage: stg, From: p.From, To: p.To, Page: 1}
				if src == "1" && !p.wide() {
					pv := p.provNames()
					for _, x := range p.Cities {
						if a, b, ok := strings.Cut(x, "/"); ok && !pv[a] && provID(a) != "" {
							v := u
							v.Prov, v.CityName = provID(a), b
							q = append(q, v)
						}
					}
					for _, pv := range p.Provs {
						v := u
						v.Prov = pv
						q = append(q, v)
					}
				} else {
					q = append(q, u)
				}
			}
		}
	}
	for i, j := 0, len(q)-1; i < j; i, j = i+1, j-1 {
		q[i], q[j] = q[j], q[i]
	}
	return q
}

// siteUnits 列出一个已适配官网要读的栏目。
func (c *Crawler) siteUnits(s Site, p Params) (q []Unit) {
	gp := set(p.Groups)
	u := Unit{From: p.From, To: p.To, Page: 1}
	for _, g := range p.Groups {
		u.Groups = append(u.Groups, groupName(g))
	}
	if len(s.Pages) > 0 {
		for _, g := range []string{"T", "I", "C", "R", "K"} {
			if len(gp) == 0 || gp[g] {
				for _, l := range s.Pages[g] {
					v := u
					v.Group, v.Stage = g, l
					q = append(q, v)
				}
			}
		}
		return
	}
	if s.Kind != "zcy" {
		return []Unit{u}
	}
	for _, g := range []string{"T", "I", "C", "R", "K", "N"} {
		if len(gp) > 0 && (g == "N" && !gp["T"] || g != "N" && !gp[g]) {
			continue
		}
		for _, code := range s.Codes[g] {
			for to := p.To; to >= p.From; to = addDays(to, -10) { // 每 10 天一段，避免翻页过深
				v := u
				v.Group, v.Stage, v.To, v.From = g, code, to, max(p.From, addDays(to, -9))
				q = append(q, v)
			}
		}
	}
	return
}

// pickSites 按所选地区留下官网，并倒序排好（末尾先采）。
func (c *Crawler) pickSites(p Params) []string {
	names, cs, some := p.provNames(), set(p.Cities), map[string]bool{}
	for x := range cs {
		a, _, _ := strings.Cut(x, "/")
		some[a] = true
	}
	var out []string
	for i := len(p.Sites) - 1; i >= 0; i-- {
		s := c.site(p.Sites[i])
		// 只选了市的时候，省级采购网、交易平台也要看，采到后按地名留下所选的市
		if s.URL != "" && (p.wide() || s.Prov == "" || names[s.Prov] || cs[s.Prov+"/"+s.City] || some[s.Prov] && s.City == "" && s.Kind != "auto") {
			out = append(out, p.Sites[i])
		}
	}
	return out
}

func (c *Crawler) Start(p Params) error {
	if p.From > p.To {
		p.From, p.To = p.To, p.From
	}
	for _, d := range []string{p.From, p.To} {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return errors.New("日期格式不对")
		}
	}
	if p.To > today() {
		p.To = today()
	}
	if m := addDays(today(), -364); p.From < m {
		return fmt.Errorf("官网只提供最近一年的数据，开始日期不能早于 %s", m)
	}
	if p.From > p.To {
		return errors.New("开始日期还没到")
	}
	if p.Delay < 3 {
		p.Delay = 3
	}
	c.mu.Lock()
	ss := c.pickSites(p)
	c.mu.Unlock()
	p.Sites = nil // 名单很长，只在 Job.Sites 里留一份
	q := c.buildQueue(p)
	if len(q) == 0 && len(ss) == 0 {
		return errors.New("按当前勾选没有可采集的内容，请检查来源和分类的组合")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return errors.New("正在采集中，请先暂停")
	}
	c.job = &Job{P: p, Queue: q, Sites: ss, SiteTotal: len(ss), Started: time.Now(), Warns: []string{}}
	c.launch()
	return nil
}

func (c *Crawler) launch() {
	c.job.Full = false // 需持锁
	c.running = true
	c.job.State, c.job.Msg = "running", ""
	c.stop, c.wake = make(chan struct{}), make(chan struct{}, 1)
	c.save()
	c.busy, c.job.MainErr = map[string]string{}, ""
	select {
	case <-c.act:
	default:
	}
	go c.run(c.stop, c.wake)
}

func (c *Crawler) Resume() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return nil
	}
	if c.job == nil || len(c.job.Queue)+len(c.job.Sites)+len(c.job.Asks) == 0 {
		return errors.New("没有可继续的任务")
	}
	c.launch()
	return nil
}

// add 存下采到的公告；免费条数用完就停下来，等用户注册后接着采。
func (c *Crawler) add(rs []Rec) (int, error) {
	n, err := c.st.Add(rs)
	if errors.Is(err, errFull) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.running {
			c.job.Seen += n
			c.job.Added += n
			c.job.Full = true
			c.pause()
			c.job.Msg = "免费使用已到，注册后点“继续”接着采"
			c.save()
		}
		err = errExpired
	}
	return n, err
}

func (c *Crawler) Pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pause()
}

func (c *Crawler) pause() {
	if c.running {
		c.running = false
		close(c.stop)
		c.job.State, c.job.Msg = "paused", "已暂停"
		c.capImg, c.capTok = "", ""
		c.save()
	}
}

// Cancel 放弃剩余任务，已采到的数据保留。
func (c *Crawler) Cancel() {
	c.Pause()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job != nil {
		c.job.Sites, c.job.Asks = nil, nil
		c.job.Queue, c.job.State, c.job.Msg = nil, "done", "已结束，采到的信息都已保留"
		c.save()
	}
}

func (c *Crawler) SetDelay(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job != nil && n >= 3 {
		c.job.P.Delay = n
	}
}

func (c *Crawler) Captcha(code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.capTok != "" && code != "" {
		c.pass = c.capTok + "#" + code
		c.capTok, c.capImg = "", ""
		select {
		case c.wake <- struct{}{}:
		default:
		}
	}
}

func (c *Crawler) RefreshCaptcha() error {
	b, err := c.get(baseURL + "/information/captcha")
	if err != nil {
		return err
	}
	var r struct {
		Data struct{ CaptchaToken, CaptchaImage string }
	}
	if err = json.Unmarshal(b, &r); err != nil || r.Data.CaptchaToken == "" {
		return errors.New("获取验证码失败，请稍后再试")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		c.capTok, c.capImg = r.Data.CaptchaToken, r.Data.CaptchaImage
	}
	return nil
}

const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 ZhaobiaoCaiji/1.1"

func (c *Crawler) do(req *http.Request) ([]byte, http.Header, error) {
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	r, err := c.hc.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("连接失败：%v", errors.Unwrap(err))
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 12<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("读取中断：%v", err)
	}
	if r.StatusCode != 200 {
		return nil, nil, &statusErr{r.StatusCode}
	}
	return b, r.Header, nil
}

type statusErr struct{ code int }

func (e *statusErr) Error() string {
	if e.code == 429 {
		return "网站要求验证码或提示访问频繁"
	}
	if e.code == 403 || e.code == 412 || e.code == 418 {
		return fmt.Sprintf("网站拒绝了访问（HTTP %d）", e.code)
	}
	return fmt.Sprintf("网站返回错误（HTTP %d）", e.code)
}

func (c *Crawler) get(u string) ([]byte, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	b, _, err := c.do(req)
	return b, err
}

type apiResp struct {
	Code         int
	Message      string
	CaptchaToken string
	CaptchaImage string
	Data         struct {
		Total, Pages int
		Records      []struct {
			ID, PublishTime, Title, URL, BusinessTypeText, InformationType, InformationTypeText string
			ProvinceText, Province, TransactionSourcesPlatformText                              string
		}
	}
}

func (c *Crawler) query(u Unit, pass string) (*apiResp, error) {
	f := url.Values{"SOURCE_TYPE": {u.Src}, "DEAL_TIME": {"06"}, "TIMEBEGIN": {u.From}, "TIMEEND": {u.To},
		"DEAL_CLASSIFY": {u.Biz}, "DEAL_STAGE": {u.Stage}, "PAGENUMBER": {fmt.Sprint(u.Page)}}
	if u.Prov != "" {
		f.Set("DEAL_PROVINCE", u.Prov)
	}
	if u.City != "" {
		f.Set("DEAL_CITY", u.City)
	}
	if u.Plat != "" {
		f.Set("BID_PLATFORM", u.Plat)
	}
	req, err := http.NewRequest("POST", baseURL+"/information/pubTradingInfo/getTradList", strings.NewReader(f.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", baseURL+"/deal/dealList.html")
	req.Header.Set("Origin", baseURL)
	req.Header.Set("X-Pass-Token", pass)
	b, _, err := c.do(req)
	if err != nil {
		return nil, err
	}
	var r apiResp
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, errors.New("网站返回的不是数据（可能在维护或网络被拦截）")
	}
	return &r, nil
}

var jsObj = regexp.MustCompile(`(?s)=\s*(\{.*\})`)

// loadAreas 取官网自己的城市、央企平台清单，用于细分查询。
func (c *Crawler) loadAreas() {
	if c.areaOK {
		return
	}
	read := func(name string, v any) bool {
		p := c.dir + "/" + name
		b, err := c.get(baseURL + "/data/" + name)
		fresh := err == nil
		if !fresh {
			if b, err = os.ReadFile(p); err != nil {
				return false
			}
		}
		m := jsObj.FindSubmatch(b)
		if m == nil || json.Unmarshal(m[1], v) != nil {
			return false
		}
		if fresh {
			os.WriteFile(p, b, 0o644)
		}
		return true
	}
	var ct map[string][]KV
	var pf struct{ CentralPlatform []KV }
	a, b := read("area.js", &ct), read("platform.js", &pf)
	c.cities, c.plats, c.areaOK = ct, pf.CentralPlatform, a && b
}

// split 把超过上限的单元拆小：先按日期对半，再按省、市或央企平台。
func (c *Crawler) split(u Unit) []Unit {
	mk := func(f func(*Unit)) Unit { v := u; v.Page = 1; f(&v); return v }
	if u.From < u.To {
		mid := addDays(u.From, daysBetween(u.From, u.To)/2)
		return []Unit{mk(func(v *Unit) { v.To = mid }), mk(func(v *Unit) { v.From = addDays(mid, 1) })}
	}
	var out []Unit
	switch {
	case u.Src == "1" && u.Prov == "":
		for i := len(provinces) - 1; i >= 0; i-- {
			out = append(out, mk(func(v *Unit) { v.Prov = provinces[i].ID }))
		}
	case u.Src == "1" && u.City == "":
		c.loadAreas()
		seen := map[string]bool{}
		for _, x := range c.cities[u.Prov] {
			if !seen[x.ID] {
				seen[x.ID] = true
				out = append(out, mk(func(v *Unit) { v.City = x.ID }))
			}
		}
	case u.Src == "2" && u.Plat == "":
		c.loadAreas()
		seen := map[string]bool{}
		for _, x := range c.plats {
			if !seen[x.ID] {
				seen[x.ID] = true
				out = append(out, mk(func(v *Unit) { v.Plat, v.PlatName = x.ID, x.Name }))
			}
		}
	}
	// 有些公告没有标注城市或平台，父级自己也采满 1000 条，防止漏掉
	if len(out) > 0 && (u.Prov != "" || u.Src == "2") {
		out = append(out, mk(func(v *Unit) { v.NoSplit = true }))
	}
	return out
}

func (c *Crawler) label(u Unit) string {
	d := u.From
	if u.To != u.From {
		d += " 至 " + u.To
	}
	s := d + " · " + srcNames[u.Src] + " · " + bizOf[u.Biz] + " · " + groupName(stageGroup[u.Stage])
	for _, p := range provinces {
		if p.ID == u.Prov {
			s += " · " + p.Name
		}
	}
	if u.CityName != "" {
		s += u.CityName
	} else {
		for _, x := range c.cities[u.Prov] {
			if x.ID == u.City && u.City != "" {
				s += x.Name
			}
		}
	}
	if u.PlatName != "" {
		s += " · " + u.PlatName
	}
	return s
}

// wait 等待一段时间，暂停时立即返回 false。
func (c *Crawler) wait(stop chan struct{}, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-stop:
		return false
	case <-t.C:
		return true
	}
}

func (c *Crawler) set(stop chan struct{}, f func(*Job)) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stop != stop || !c.running {
		return false
	}
	f(c.job)
	return true
}

// halt 停下平台这一路，各地官网继续采。
func (c *Crawler) halt(stop chan struct{}, msg string) {
	c.set(stop, func(j *Job) { j.State, j.MainErr = "running", msg; c.save() })
}

func (c *Crawler) loop(stop, wake chan struct{}) {
	fails, busy := 0, 0
	for {
		var u Unit
		var delay int
		var pass string
		var reg Params
		empty := false
		if !c.set(stop, func(j *Job) {
			if len(j.Queue) == 0 {
				j.State, j.Msg, j.Current, empty = "running", "", "", true
				return
			}
			u, reg = j.Queue[len(j.Queue)-1], j.P
			j.State = "running"
			j.Current, j.Page, delay = c.label(u), u.Page, j.P.Delay
			if u.Page == 1 {
				j.PageTotal = 0
			}
			pass, c.pass = c.pass, ""
		}) || empty {
			return
		}
		var err error
		var recs []Rec
		more := false
		var kids []Unit
		warn := ""
		pages := 0
		{
			var r *apiResp
			if u.CityName != "" && u.City == "" && !u.CityOK {
				c.loadAreas()
				for _, x := range c.cities[u.Prov] {
					if x.Name == u.CityName || shortCity(x.Name) == shortCity(u.CityName) {
						u.City = x.ID
						break
					}
				}
				u.CityOK = u.City != ""
			}
			r, err = c.query(u, pass)
			if err == nil {
				switch r.Code {
				case 200:
					if r.Data.Total >= siteCap && !u.NoSplit && u.Page == 1 {
						kids = c.split(u)
					}
					if kids == nil {
						recs = toRecs(u, r)
						for i := range recs {
							if u.CityOK && u.CityName != "" {
								recs[i].City = u.CityName
							}
						}
						recs = reg.inCats(reg.inRegion(recs))
						pages = min(r.Data.Pages, siteCap/20)
						more = u.Page < pages && len(r.Data.Records) > 0
						if r.Data.Total >= siteCap && !u.NoSplit && u.Page == 1 {
							warn = c.label(u) + "：当天超过 1000 条，官网只开放前 1000 条"
						}
					}
				case 829:
					if !c.set(stop, func(j *Job) {
						j.State, j.Msg = "captcha", "官网要求输入验证码"
						c.capTok, c.capImg = r.CaptchaToken, r.CaptchaImage
						c.save()
					}) {
						return
					}
					select {
					case <-stop:
						return
					case <-wake:
					}
					skip := false
					c.set(stop, func(*Job) { skip, c.skipMain = c.skipMain, false })
					if skip {
						c.halt(stop, "全国公共资源交易平台要验证码，剩下的部分您选了跳过；点“继续”可以接着采")
						return
					}
					continue
				case 800:
					busy++
					d := time.Duration(min(5*busy, 30)) * 60 * c.unitDur
					until := time.Now().Add(d).Format("15:04")
					if !c.set(stop, func(j *Job) {
						j.State, j.Msg = "waiting", "官网提示访问太频繁，"+until+" 自动继续"
						c.save()
					}) || !c.wait(stop, d) {
						return
					}
					continue
				case 804: // 页码超出开放范围
				default:
					err = fmt.Errorf("官网提示：%s（%d）", r.Message, r.Code)
				}
			}
		}
		if err != nil {
			fails++
			var se *statusErr
			if errors.As(err, &se) && (se.code == 403 || se.code == 412) {
				c.halt(stop, err.Error()+"。请过一会儿再点“继续”；开着 VPN 的话先关掉试试")
				return
			} else if fails >= 6 {
				c.halt(stop, err.Error()+"。已重试多次，请检查网络后点“继续”")
				return
			} else {
				d := time.Duration(10*fails*fails) * c.unitDur
				if !c.set(stop, func(j *Job) {
					j.State, j.Msg = "waiting", fmt.Sprintf("%s，%d 秒后重试（第 %d 次）", err, 10*fails*fails, fails)
				}) || !c.wait(stop, d) {
					return
				}
				continue
			}
		}
		fails, busy = 0, 0
		n, e := c.add(recs)
		if e != nil {
			c.halt(stop, "写入本地数据失败："+e.Error())
			return
		}
		if !c.set(stop, func(j *Job) {
			j.Pages++
			j.Seen += len(recs)
			j.Added += n
			j.Msg = ""
			if pages > 0 {
				j.PageTotal = pages
			}
			if warn != "" && len(j.Warns) < 200 {
				j.Warns = append(j.Warns, warn)
			}
			if more {
				j.Queue[len(j.Queue)-1].Page++
			} else {
				j.Queue = append(j.Queue[:len(j.Queue)-1], kids...)
				if kids == nil {
					j.Done++
				}
			}
			c.save()
		}) {
			return
		}
		d := float64(delay) * (0.8 + 0.6*rand.Float64())
		if !c.wait(stop, time.Duration(d*float64(c.unitDur))) {
			return
		}
	}
}

func toRecs(u Unit, r *apiResp) []Rec {
	var out []Rec
	for _, x := range r.Data.Records {
		t := strings.Join(strings.Fields(html.UnescapeString(x.Title)), " ")
		if t == "" || !strings.HasPrefix(x.URL, "/") {
			continue
		}
		stg := x.InformationType
		if stageGroup[stg] == "" {
			stg = u.Stage
		}
		d := x.PublishTime
		if len(d) > 10 {
			d = d[:10]
		}
		pv := x.ProvinceText
		for _, p := range provinces {
			if strings.HasPrefix(pv, p.Name) {
				pv = p.Name
			}
		}
		if u.Src == "2" || pv == "" {
			pv = "央企及部委"
		}
		out = append(out, Rec{ID: x.ID, URL: "https://www.ggzy.gov.cn" + x.URL, Title: t, Date: d, Biz: bizOf[u.Biz],
			Group: groupName(stageGroup[stg]), Info: x.InformationTypeText, Prov: pv, Plat: x.TransactionSourcesPlatformText,
			Src: srcNames[u.Src], Sector: sectorOf(t), Owner: ownerOf(u.Src, t)})
	}
	return out
}

// SkipCaptcha 不输平台的验证码，平台剩下的先不采。
func (c *Crawler) SkipCaptcha() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.capTok == "" {
		return
	}
	c.capTok, c.capImg, c.skipMain = "", "", true
	select {
	case c.wake <- struct{}{}:
	default:
	}
}
