package main

import "testing"

func TestWork(t *testing.T) {
	for _, x := range []struct {
		t   string
		eng bool
		w   string
	}{{"中心医院西B地块项目施工总承包招标公告", true, "工程施工"}, {"污水管网改造提升工程勘察设计招标公告", true, "勘察设计"}, {"连接道路改建工程施工监理招标公告", true, "工程监理"},
		{"某县农村公路建设项目施工图设计招标公告", true, "勘察设计"}, {"产业园设计施工总承包（EPC）招标公告", true, "设计施工总承包"}, {"学校改扩建项目设计、施工一体化招标", true, "设计施工总承包"},
		{"某省建筑设计研究院办公楼改造工程施工招标公告", true, "工程施工"}, {"省道大修工程沥青采购招标公告", true, "设备材料"}, {"水库除险加固工程全过程造价咨询", true, "造价咨询检测"}, {"施工图审查服务招标", true, "造价咨询检测"},
		{"某县通硬化路建设项目三标段（二次）招标公告", true, "工程施工"}, {"关于延期开标的通知", true, "其他工程"},
		{"实验中学食堂食材配送服务采购公告", false, ""}, {"政务系统平台设计开发服务", false, ""}, {"某街道道路改造工程设计服务竞争性磋商公告", false, "勘察设计"}, {"老旧小区改造工程施工竞争性磋商公告", false, "工程施工"},
		{"国省干线公路平交道口安装照明设计项目中标结果公示", false, "勘察设计"}, {"物业管理服务采购公告", false, ""}, {"装修项目施工招标代理单位比选公告", false, ""}, {"教育局办公场所装饰装修项目成交结果公告", false, "工程施工"}, {"工程结算审计服务采购", false, ""}} {
		if w := workOf(x.t, x.eng); w != x.w {
			t.Errorf("%s → %q，应为 %q", x.t, w, x.w)
		}
	}
	rs := []Rec{{ID: "1", Date: "2026-01-01", Biz: "工程建设", Title: "甲县污水管网工程勘察设计招标公告"}, {ID: "2", Date: "2026-01-01", Biz: "工程建设", Title: "乙县污水管网工程施工招标公告"},
		{ID: "3", Date: "2026-01-01", Biz: "政府采购", Title: "丙县道路改造工程设计服务磋商公告"}, {ID: "4", Date: "2026-01-01", Biz: "政府采购", Title: "丁县食堂食材采购公告信息"}}
	st, _ := openStore(t.TempDir() + "/r")
	st.Add(append([]Rec{}, rs...))
	l := st.List(Filter{Biz: []string{"勘察设计"}})
	if f := l.Facets["biz"]; l.Total != 2 || f["勘察设计"] != 2 || f["工程施工"] != 1 || f["政府采购"] != 2 {
		t.Error(l)
	}
	p := Params{Biz: []string{"01"}, Works: []string{"勘察设计"}}
	src := map[string]bool{}
	for _, u := range newCrawler(st, t.TempDir()).buildQueue(Params{From: "2026-01-01", To: "2026-01-01", Srcs: []string{"1"}, Biz: p.Biz, Works: p.Works, Groups: []string{"T"}}) {
		src[u.Biz] = true
	}
	if len(src) != 2 || !src["01"] || !src["02"] {
		t.Error(src)
	}
	if k := p.inCats(append([]Rec{}, rs...)); len(k) != 2 {
		t.Error(k)
	}
}
