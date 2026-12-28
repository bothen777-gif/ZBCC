package main

import (
	"regexp"
	"sort"
	"strings"
	"sync"
)

// 地区识别：由官网名单得到“省 → 市 → 区县”，用来判断一条公告属于哪个市。

type place struct{ name, city string }

type gazetteer struct {
	cities map[string][]string // 省 → 市（直辖市为区县）
	places map[string][]place  // 省 → 地名，先市后县
	full   []struct{ name, prov, city string }
}

// 名单里没有官网、但选地区时应该有的
var moreCities = map[string]string{
	"重庆": "万州区 涪陵区 大渡口区 江北区 九龙坡区 南岸区 北碚区 渝北区 巴南区 江津区 合川区 璧山区 潼南区 梁平区 开州区",
	"天津": "河东区 河西区 南开区 红桥区 东丽区 西青区 津南区 静海区", "海南": "万宁市 保亭黎族苗族自治县"}

var citySuffix = regexp.MustCompile(`(?:(?:土家|朝鲜|布依|哈尼|傈僳|景颇|蒙古|柯尔克孜|哈萨克|藏|羌|彝|回|苗|侗|白|傣|壮|黎|满|仡佬|瑶)族?)*自治[州县]$|地区$|林区$|新区$|[市盟]$`)

func shortCity(s string) string { return citySuffix.ReplaceAllString(s, "") }

var gazOnce sync.Once
var gazData gazetteer

func gaz() *gazetteer {
	gazOnce.Do(func() {
		g := &gazData
		g.cities, g.places = map[string][]string{}, map[string][]place{}
		_, ps := parsePortals(portalsTSV)
		seen := map[string]bool{}
		add := func(prov, city string) {
			if city != "" && !seen[prov+city] {
				seen[prov+city] = true
				g.cities[prov] = append(g.cities[prov], city)
			}
		}
		county := map[string]map[string]string{}
		for _, s := range ps {
			add(s.Prov, s.City)
			if n := strings.TrimSuffix(s.Name, "政府"); s.Level == "县" && s.Dept == "政府" && s.City != "" && n != s.City && len([]rune(n)) >= 2 {
				if county[s.Prov] == nil {
					county[s.Prov] = map[string]string{}
				}
				if o, ok := county[s.Prov][n]; ok && o != s.City {
					county[s.Prov][n] = "" // 同省重名的区，不猜
				} else {
					county[s.Prov][n] = s.City
				}
			}
		}
		for p, l := range moreCities {
			for _, x := range strings.Fields(l) {
				add(p, x)
			}
		}
		for p, l := range g.cities {
			sort.Strings(l)
			for _, x := range l {
				g.places[p] = append(g.places[p], place{x, x})
				if strings.HasSuffix(x, "市") || strings.HasSuffix(x, "州") || strings.HasSuffix(x, "盟") || strings.HasSuffix(x, "地区") {
					g.full = append(g.full, struct{ name, prov, city string }{x, p, x})
				}
			}
			var cs []place
			for n, c := range county[p] {
				if c != "" {
					cs = append(cs, place{n, c})
				}
			}
			sort.Slice(cs, func(i, j int) bool {
				if len(cs[i].name) != len(cs[j].name) {
					return len(cs[i].name) > len(cs[j].name)
				}
				return cs[i].name < cs[j].name
			})
			g.places[p] = append(g.places[p], cs...)
			for _, x := range l {
				if s := shortCity(x); s != x && len([]rune(s)) >= 2 && s != p {
					g.places[p] = append(g.places[p], place{s, x})
				}
			}
		}
		sort.Slice(g.full, func(i, j int) bool { return g.full[i].name < g.full[j].name })
	})
	return &gazData
}

func cityOf(prov, t string) string {
	for _, x := range gaz().places[prov] {
		if strings.Contains(t, x.name) {
			return x.city
		}
	}
	return ""
}

// fillRegion 补上公告所属的市；央企和部委的公告按标题里的地名归到省。
func fillRegion(r *Rec) {
	if r.City != "" {
		return
	}
	if r.Prov == "央企及部委" {
		for _, x := range gaz().full {
			if strings.Contains(r.Title, x.name) {
				r.Prov, r.City = x.prov, x.city
				return
			}
		}
		for _, p := range provinces {
			if strings.Contains(r.Title, p.Name+"省") || strings.Contains(r.Title, p.Name+"市") || strings.Contains(r.Title, p.Name+"自治区") || strings.Contains(r.Title, p.Name+"壮族") || strings.Contains(r.Title, p.Name+"回族") || strings.Contains(r.Title, p.Name+"维吾尔") {
				r.Prov = p.Name
				break
			}
		}
	}
	r.City = cityOf(r.Prov, r.Title+" "+r.Plat)
}

func (p *Params) wide() bool {
	return len(p.Cities) == 0 && (len(p.Provs) == 0 || len(p.Provs) >= len(provinces))
}

func provID(name string) string {
	for _, p := range provinces {
		if p.Name == name {
			return p.ID
		}
	}
	return ""
}

func (p *Params) provNames() map[string]bool {
	m, ids := map[string]bool{}, set(p.Provs)
	for _, v := range provinces {
		if ids[v.ID] {
			m[v.Name] = true
		}
	}
	return m
}

// inRegion 留下所选省市的公告。全国时全部留下。
func (p *Params) inRegion(rs []Rec) []Rec {
	if p.wide() {
		return rs
	}
	pv, ct := p.provNames(), set(p.Cities)
	k := rs[:0]
	for _, r := range rs {
		fillRegion(&r)
		if r.Prov == "自选网站" || pv[r.Prov] || r.City != "" && ct[r.Prov+"/"+r.City] {
			k = append(k, r)
		}
	}
	return k
}
