package main

import (
	"regexp"
	"strings"
)

// 工程建设按标题细分。平台只给到“工程建设”这一级，勘察设计、施工、监理要靠标题区分。
var workNames = []string{"工程施工", "勘察设计", "工程监理", "设计施工总承包", "设备材料", "造价咨询检测", "其他工程"}

var (
	wOrg   = regexp.MustCompile(`(?:勘察|勘测|设计|规划|研究|监理|咨询|检测|施工)+(?:研究)?(?:总)?(?:院|所|公司|有限公司|中心|集团)`)
	wEPC   = regexp.MustCompile(`(?i)EPC|工程总承包|设计施工总承包|设计(?:[、,，及和与+＋\-—/]|采购|一体化)*施工|施工(?:[、,，及和与+＋\-—/])*设计`)
	wSup   = regexp.MustCompile(`监理`)
	wDes   = regexp.MustCompile(`勘察|勘测|勘探|设计`)
	wCon   = regexp.MustCompile(`造价|咨询|检测|监测|检验|代理|审计|审查|评估|评价|可行性|可研|测绘|测量|编制|结算|决算|全过程|项目管理|代建|鉴定|保险`)
	wBuild = regexp.MustCompile(`施工|安装工程|改造工程|维修工程|修缮|装修|装饰|养护|拆除|硬化|加固`)
	wAgent = regexp.MustCompile(`招标代理(?:单位|机构|服务)|代理机构`)
	wGoods = regexp.MustCompile(`设备|材料|物资|钢材|水泥|混凝土|沥青|管材|电缆|采购|供货|供应|购置`)
	wAny   = regexp.MustCompile(`工程|建设|改造|改建|扩建|新建|标段|项目`)
	// 不是工程建设类的公告（如政府采购）里，明确是工程设计才算，排除标识、软件一类的设计
	wDesStrict = regexp.MustCompile(`勘察|勘测|图纸设计|(?:工程|道路|公路|桥|建筑|改造|改建|扩建|新建|装修|景观|绿化|水库|河道|管网|农田|校舍|大楼|施工|初步|规划|方案).{0,16}设计`)
	wNotDes    = regexp.MustCompile(`软件|系统|平台|标识|LOGO|logo|海报|包装|网站|宣传`)
)

// workOf 判断工程类型；eng 表示平台已归为工程建设。认不出时工程建设返回“其他工程”，别的返回空。
func workOf(title string, eng bool) string {
	t := wOrg.ReplaceAllString(strings.ReplaceAll(title, "施工图", "图纸"), " ")
	switch {
	case wAgent.MatchString(t):
		if eng {
			return "造价咨询检测"
		}
		return ""
	case wEPC.MatchString(t):
		return "设计施工总承包"
	case wSup.MatchString(t):
		return "工程监理"
	case eng && wDes.MatchString(t), !eng && wDesStrict.MatchString(t) && !wNotDes.MatchString(t):
		return "勘察设计"
	case strings.Contains(t, "施工"):
		return "工程施工"
	case !eng && wCon.MatchString(t):
		return ""
	case wCon.MatchString(t):
		return "造价咨询检测"
	case wBuild.MatchString(t) && (eng || strings.Contains(t, "工程") || strings.Contains(t, "装修") || strings.Contains(t, "修缮")):
		return "工程施工"
	case !eng:
		return ""
	case wGoods.MatchString(t):
		return "设备材料"
	case wAny.MatchString(t):
		return "工程施工"
	}
	return "其他工程"
}

// cats 一条公告属于哪些分类：工程建设换成细分的类；政府采购里的工程设计、施工、监理两边都算。
func (r *Rec) cats() (a, b string) {
	if r.Biz == "工程建设" {
		return r.Work, ""
	}
	return r.Biz, r.Work
}

// inCats 留下所选分类的公告。
func (p *Params) inCats(rs []Rec) []Rec {
	if len(p.Works) == 0 { // 旧版存下来的任务没有这一项
		return rs
	}
	m, ids := set(p.Works), set(p.Biz)
	for _, b := range bizNames {
		if b.ID != "01" && ids[b.ID] {
			m[b.Name] = true
		}
	}
	if len(m) >= len(workNames)+len(bizNames)-1 {
		return rs
	}
	k := rs[:0]
	for _, r := range rs {
		r.Work = workOf(r.Title, r.Biz == "工程建设")
		if a, b := r.cats(); m[a] || b != "" && m[b] {
			k = append(k, r)
		}
	}
	return k
}
