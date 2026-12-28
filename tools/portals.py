#!/usr/bin/env python3
"""由公开名录 github.com/jimmy-Smile-ltl/forager-gov 的 gov_data_records.js 生成 portals.tsv（省市县政府及其部门官网）。
用法：portals.py gov_data_records.js portals.tsv"""
import collections, json, re, sys
from urllib.parse import urlsplit

s = open(sys.argv[1], encoding='utf8').read()
D = json.JSONDecoder().raw_decode(s[s.index('{'):])[0]
SHORT = ['北京','天津','河北','山西','内蒙古','辽宁','吉林','黑龙江','上海','江苏','浙江','安徽','福建','江西','山东','河南','湖北','湖南','广东','广西','海南','重庆','四川','贵州','云南','西藏','陕西','甘肃','青海','宁夏','新疆']
def prov(p):
    if '兵团' in p: return '兵团'
    return next((x for x in SHORT if p.startswith(x)), '')
SKIP = re.compile(r'报|融媒|党校|法院|检察|纪委|监委|信访|档案|史志|地方志|保密|台湾|侨务|外事|驻')
rows, seen = [], set()
for x in D.values():
    u = x.get('u', '').strip().rstrip('#')
    if x['type'] not in ('govhome', 'gov', 'dept') or not re.match(r'https?://', u) or x.get('status') == 'dead': continue
    h = urlsplit(u).hostname or ''
    p = x['id'].split('/')
    if not h.endswith('.gov.cn') or len(p) < 3: continue
    if p[1].startswith('中央'): pv, path = '中央', []
    elif p[1].startswith('地方'):
        pv = prov(p[2]); path = [q for q in p[3:-1] if q not in ('人民政府', '并列机关') and '（' not in q]
        if not pv: continue
    else: continue
    name = x['name'].strip()
    if x['type'] == 'dept' and pv != '中央' and path and re.search(r'省.*[厅局委]', name): continue  # 挂错位置的省级部门
    if SKIP.search(name) or re.search(r'[\t\n]', name + u): continue
    if x['type'] == 'dept':
        base = path[-1] if path else ('' if pv == '中央' else p[2])
        n = re.sub(r'^(省|市|区|县|自治区|自治州|州|旗|盟|地区)(?=.{2,})', '', name)
        full = n if not base or base[:2] in n else base + n
        lv = '国家' if pv == '中央' else ['省', '市', '县'][min(len(path), 2)]; dept = n
    else:
        if pv == '中央': continue
        # 门户节点本身挂在所属区划下面
        full = path[-1] if path else p[2]
        if name not in ('人民政府',) and '政府' not in name and name != full: full = name if len(path) == 0 or name.startswith(full[:2]) else full
        lv = ['省', '市', '县'][min(len(path), 2)]; dept = '政府'; full = re.sub(r'(人民)?政府$', '', full) + '政府'
    if pv in ('北京', '上海', '天津', '重庆') and lv == '市': lv = '县'
    k = u.rstrip('/').lower().replace('https://', 'http://')
    if k in seen: continue
    seen.add(k); rows.append((pv, path[0] if path else '', lv, full, dept, u))
PROV = dict(zip(SHORT, 'beijing tj hebei shanxi nmg ln jl hlj shanghai jiangsu zj ah fujian jiangxi shandong henan hubei hunan gd gxzf hainan cq sc guizhou yn xizang shaanxi gansu qinghai nx xinjiang'.split()))
for v, h in PROV.items():  # 名录里缺省级政府门户
    if f'http://www.{h}.gov.cn' not in seen:
        z = {'内蒙古': '内蒙古自治区', '广西': '广西壮族自治区', '西藏': '西藏自治区', '宁夏': '宁夏回族自治区', '新疆': '新疆维吾尔自治区'}.get(v, v + ('市' if v in ('北京', '上海', '天津', '重庆') else '省'))
        rows.append((v, '', '省', z + '政府', '政府', f'https://www.{h}.gov.cn/'))
order = {v: i for i, v in enumerate(['中央'] + SHORT + ['兵团'])}; lo = {'国家': 0, '省': 0, '市': 1, '县': 2}
rows.sort(key=lambda r: (order[r[0]], r[1] != '', r[1], lo[r[2]], r[4] != '政府', r[3]))
open(sys.argv[2], 'w', encoding='utf8').write('#1\n' + ''.join('\t'.join(r) + '\n' for r in rows))
print(len(rows), collections.Counter(r[2] for r in rows), collections.Counter(r[4] == '政府' for r in rows)); print(collections.Counter(r[0] for r in rows))
