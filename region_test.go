package main

import "testing"

func TestRegion(t *testing.T) {
	for _, x := range [][3]string{{"安徽", "砀山县2026年农村公路养护工程招标公告", "宿州市"}, {"安徽", "宿州市第一人民医院设备采购", "宿州市"}, {"浙江", "越城区教育体育局食堂改造", "绍兴市"},
		{"云南", "大理州人民医院采购", "大理白族自治州"}, {"江苏", "鼓楼区道路维修", ""}, {"北京", "朝阳区绿化养护", "朝阳区"}, {"安徽", "农村公路养护", ""},
		{"央企及部委", "中铁某局江苏省徐州市地铁项目部钢材采购", "徐州市"}} {
		r := Rec{Prov: x[0], Title: x[1]}
		if fillRegion(&r); r.City != x[2] {
			t.Errorf("%v → %s %s", x, r.Prov, r.City)
		}
	}
	n := 0
	for _, p := range provinces {
		if len(gaz().cities[p.Name]) == 0 {
			t.Error(p.Name, "没有城市")
		}
		n += len(gaz().cities[p.Name])
	}
	if n < 400 {
		t.Error(n)
	}
	p := Params{Provs: []string{"340000"}, Cities: []string{"江苏/徐州市"}}
	rs := p.inRegion([]Rec{{Prov: "安徽", Title: "甲"}, {Prov: "江苏", Title: "沛县道路工程"}, {Prov: "江苏", Title: "南京市道路工程"}, {Prov: "央企及部委", Title: "钢材采购"}, {Prov: "自选网站"}})
	if len(rs) != 3 {
		t.Error(rs)
	}
	st, _ := openStore(t.TempDir() + "/r")
	st.Add([]Rec{{ID: "1", Prov: "安徽", Title: "宿州市甲项目招标公告", Date: "2026-01-01"}, {ID: "2", Prov: "江苏", Title: "沛县乙道路工程招标公告", Date: "2026-01-01"}, {ID: "3", Prov: "江苏", Title: "南京市丙道路工程招标公告", Date: "2026-01-01"}})
	if l := st.List(Filter{Prov: []string{"安徽"}, City: []string{"江苏/徐州市"}}); l.Total != 2 || l.Facets["prov"]["江苏"] != 2 || l.Facets["city"]["江苏/南京市"] != 1 {
		t.Error(l)
	}
	// 按市采：平台用城市编号，省级站按地名留，市里的官网直接留
	c := newCrawler(st, t.TempDir())
	q := c.buildQueue(Params{From: "2026-01-01", To: "2026-01-02", Srcs: []string{"1"}, Biz: []string{"01"}, Groups: []string{"T"}, Cities: []string{"江苏/徐州市"}})
	if len(q) == 0 || q[0].Prov != "320000" || q[0].CityName != "徐州市" {
		t.Error(q)
	}
	var ids []string
	for _, s := range c.all {
		ids = append(ids, s.ID)
	}
	got := c.pickSites(Params{Sites: ids, Cities: []string{"江苏/徐州市"}})
	ok := false
	for _, id := range got {
		s := c.site(id)
		if s.Prov != "江苏" || s.City != "" && s.City != "徐州市" {
			t.Error(s)
		}
		ok = ok || id == "js-zfcg"
	}
	if !ok || len(got) < 20 {
		t.Error(ok, len(got))
	}
	if l := len(c.pickSites(Params{Sites: ids})); l != len(ids) {
		t.Error(l)
	}
}
