package main

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"fmt"
	"os"
	"strings"
)

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		return r
	}, s)))
	return b.String()
}

func writeXlsx(path string, rs []Rec) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
	}()
	z := zip.NewWriter(f)
	put := func(name, s string) {
		if err == nil {
			w, e := z.Create(name)
			if e == nil {
				_, e = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + s))
			}
			err = e
		}
	}
	const ns = `http://schemas.openxmlformats.org/`
	put("[Content_Types].xml", `<Types xmlns="`+ns+`package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`)
	put("_rels/.rels", `<Relationships xmlns="`+ns+`package/2006/relationships"><Relationship Id="rId1" Type="`+ns+`officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	put("xl/workbook.xml", `<workbook xmlns="`+ns+`spreadsheetml/2006/main" xmlns:r="`+ns+`officeDocument/2006/relationships"><sheets><sheet name="招标信息" sheetId="1" r:id="rId1"/></sheets><definedNames><definedName name="_xlnm._FilterDatabase" localSheetId="0" hidden="1">招标信息!$A$1:$I$`+fmt.Sprint(len(rs)+1)+`</definedName></definedNames></workbook>`)
	put("xl/_rels/workbook.xml.rels", `<Relationships xmlns="`+ns+`package/2006/relationships"><Relationship Id="rId1" Type="`+ns+`officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="`+ns+`officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`)
	put("xl/styles.xml", `<styleSheet xmlns="`+ns+`spreadsheetml/2006/main"><fonts count="3"><font><sz val="11"/><name val="微软雅黑"/></font><font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name val="微软雅黑"/></font><font><u/><sz val="11"/><color rgb="FF0369A1"/><name val="微软雅黑"/></font></fonts><fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FF0F2A43"/></patternFill></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="4"><xf fontId="0" applyFont="1" applyAlignment="1"><alignment vertical="center"/></xf><xf fontId="1" fillId="2" applyFont="1" applyFill="1" applyAlignment="1"><alignment vertical="center"/></xf><xf fontId="2" applyFont="1" applyAlignment="1"><alignment vertical="center"/></xf><xf fontId="0" applyFont="1" applyAlignment="1"><alignment vertical="center" wrapText="1"/></xf></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`)
	if err != nil {
		return err
	}
	zw, err := z.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return err
	}
	w := bufio.NewWriter(zw)
	w.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="` + ns + `spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>`)
	for i, x := range []int{12, 70, 12, 12, 12, 12, 30, 20, 50} {
		fmt.Fprintf(w, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, x)
	}
	w.WriteString(`</cols><sheetData>`)
	row := func(n int, st [9]int, v [9]string) {
		fmt.Fprintf(w, `<row r="%d">`, n)
		for i, s := range v {
			ref := string(rune('A'+i)) + fmt.Sprint(n)
			if i == 8 && n > 1 && len(s) < 250 { // 公式链接没有 65530 条的限制
				q := strings.ReplaceAll(s, `"`, `""`)
				fmt.Fprintf(w, `<c r="%s" s="2" t="str"><f>HYPERLINK("%s")</f><v>%s</v></c>`, ref, esc(q), esc(s))
				continue
			}
			fmt.Fprintf(w, `<c r="%s" s="%d" t="inlineStr"><is><t>%s</t></is></c>`, ref, st[i], esc(s))
		}
		w.WriteString(`</row>`)
	}
	row(1, [9]int{1, 1, 1, 1, 1, 1, 1, 1, 1}, [9]string{"发布日期", "标题", "业务类型", "行业", "信息类型", "地区", "来源平台", "数据来源", "网址"})
	for i, r := range rs {
		cat, _ := r.cats()
		row(i+2, [9]int{1: 3}, [9]string{r.Date, r.Title, cat, r.Sector, r.Group, r.Prov, r.Plat, r.Src, r.URL})
	}
	fmt.Fprintf(w, `</sheetData><autoFilter ref="A1:I%d"/></worksheet>`, len(rs)+1)
	if err = w.Flush(); err != nil {
		return err
	}
	return z.Close()
}
