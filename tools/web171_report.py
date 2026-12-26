"""离线整理已采集的网页图鉴事实，生成核对工作簿；不访问网络或游戏存档。"""
from collections import Counter, defaultdict
from pathlib import Path
import json
import math
import unicodedata

from openpyxl import Workbook, load_workbook
from openpyxl.styles import Alignment, Font, PatternFill
from openpyxl.utils import get_column_letter

DOCS = Path(__file__).resolve().parents[1] / 'docs'
OUT = DOCS / '球员图鉴与技能-v1.7.1.xlsx'
POS = {'FW': '前锋', 'MF': '中场', 'DF': '后卫', 'GK': '门将'}
TRIG = {'pass': '组织进攻', 'shoot': '射门', 'save': '门将扑救', 'defend': '防守', 'dribble': '突破'}
FIELDS = ['atk', 'def', 'org', 'phy', 'gk']


def compact(obj):
    return json.dumps(obj, ensure_ascii=False, separators=(',', ':')) if obj is not None else ''


def width(text):
    return sum(2 if unicodedata.east_asian_width(c) in 'WFA' else 1 for c in str(text))


def sheet(book, title, headers, sizes, rows, freeze='B2'):
    page = book.create_sheet(title)
    page.freeze_panes = freeze
    page.sheet_view.showGridLines = False
    page.sheet_properties.pageSetUpPr.fitToPage = True
    page.sheet_properties.tabColor = '146C63'
    assert len(headers) == len(sizes)
    for col, size in enumerate(sizes, 1):
        page.column_dimensions[get_column_letter(col)].width = size
    page.append(headers)
    for row in rows:
        assert len(row) == len(headers)
        page.append(row)
    page.auto_filter.ref = page.dimensions
    for i, cells in enumerate(page, 1):
        lines = 1
        for cell, size in zip(cells, sizes):
            if isinstance(cell.value, str):
                cell.data_type = 's'
                lines = max(lines, math.ceil(width(cell.value) / (size - 2)))
            cell.font = Font(name='Microsoft YaHei', size=10, bold=i == 1 or cell.column == 1,
                             color='FFFFFF' if i == 1 else '153C42')
            cell.alignment = Alignment(vertical='center', wrap_text=True)
            cell.fill = PatternFill('solid', fgColor='175F5B' if i == 1 else ('EFF6F5' if i % 2 else 'FFFFFF'))
        page.row_dimensions[i].height = min(380, 18 * lines + 11)
    return page.max_row - 1


def main():
    data = json.loads((DOCS / 'web171-catalog.json').read_text(encoding='utf-8'))
    tips = json.loads((DOCS / 'web171-atlas-tips.json').read_text(encoding='utf-8'))
    cards = {p['n']: p for p in data['players']}
    defs = {s['n']: s for s in data['definitions']}
    assert len(cards) == len(data['players']) == len({p['id'] for p in cards.values()}) == 926
    assert len(defs) == len(data['definitions']) == 506
    assert {p['n'] for p in tips} == {p['n'] for p in cards.values() if p['atlas']}
    assert len({p['n'] for p in tips}) == len(tips) == 820
    for tab, spec in data['counts'].items():
        indexes = [(t['page'] - 1) * 12 + t['slot'] for t in tips if t['tab'] == tab]
        assert indexes == list(range(1, spec['total'] + 1)) and math.ceil(len(indexes)/12) == spec['pages']
    tip_map = {}
    for t in tips:
        p = cards[t['n']]
        assert all(p['atlas'][key] == t[key] for key in ('tab', 'page', 'slot'))
        assert p['atlas']['info'].split() == [POS[p['pos']], str(p['ovr'])], (p['n'], p['atlas'])
        tip_map[t['n']] = t['tip'].strip()
    owners = defaultdict(list)
    source = Counter()
    check = Counter()
    exceptions = []
    visible, extra, skills = [], [], []
    for name in list(tip_map) + [n for n in cards if n not in tip_map]:
        p = cards[name]
        a = p['atlas'] or {}
        base = p['base']
        assert all(isinstance(base[k], int) for k in FIELDS)
        d = p['resolved'] or {}
        sn = p.get('skill') or ''
        tip = tip_map.get(name, '')
        expected = f"{sn}：{d['summary']}" if sn else ''
        method = '无技能名'
        if sn:
            assert d['n'] == sn and d['trig'] in TRIG
            owners[sn].append(name)
            if sn not in defs:
                method = '仅按卡解析'
            elif any(d.get(k) != defs[sn].get(k) for k in ('trig','fx','mech','rkMech','summary')):
                method = '与同名定义有别'
            else:
                method = '同名定义一致'
        source[method] += 1
        result = '图鉴外' if not a else ('一致' if tip == expected else '需核对')
        if a and not tip and not expected:
            result = '均无技能提示'
        if a and tip and not sn:
            result = '无名有提示'
        check[result] += 1
        if result in ('需核对', '无名有提示') or method == '与同名定义有别':
            exceptions.append([name, sn, method, result, tip, expected, defs.get(sn, {}).get('summary')])
        trig = TRIG.get(d.get('trig'), '')
        grade = data['rarity'][p['r']]
        row = [name, a.get('tab','图鉴外'), a.get('page'), a.get('slot'), grade, POS[p['pos']], p['ovr'],
               sn, trig, p.get('requirement'), tip or d.get('summary'), result, method,
               *(base[k] for k in FIELDS), p.get('nat'), p.get('club'), p.get('birth'), p.get('en'),
               p['id'], p.get('skill0'), '是' if p.get('gen') else '']
        (visible if a else extra).append(row)
        if sn:
            fx = d['fx']
            ctrl = fx.get('ctrl') or {}
            skills.append([name, sn, grade, trig, method, result, tip, d['summary'],
                           *[fx.get(k) for k in ['onT','goal','block','save','dur']],
                           compact(fx.get('team')), compact(fx.get('opp')), ctrl.get('s'), ctrl.get('v'), ctrl.get('dur'),
                           compact(fx.get('inj')), compact(d.get('mech')), compact(d.get('rkMech')), compact(fx)])
    print('卡片',source,'提示',check,'有技能的卡',len(skills),'涉及技能名',len(owners))
    print('可见有技能',sum(bool(r[7]) for r in visible),'图鉴外有技能',sum(bool(r[7]) for r in extra))
    print('图鉴外分类',Counter(r[4] for r in extra),'门槛',Counter(r[9] for r in visible+extra if r[7]))
    print('差异样例',[(row[:4],row[4][:72]) for row in exceptions[:10]])
    dictionary = [[n,TRIG.get(d['trig'], d['trig']),len(owners.get(n,[])), '、'.join(owners.get(n,[])),d['summary'],compact(d['fx']),compact(d.get('mech')),compact(d.get('rkMech'))] for n,d in defs.items()]
    youth = [[POS[pos],item['n'],item['kind'],TRIG[item['trig']],item['id'],compact(item['fx']),compact(item.get('mech'))] for pos,rows in data['youthRanges'].items() for item in rows]
    notes = [
        ['来源',data['title']+'  '+data['source']+'  2026-12-17；非官方历史原版数据，非我方服务端配置。'],
        ['图鉴可见卡',f'{len(visible)} 张，按网页七个标签及原页次排列；其中 {sum(bool(r[7]) for r in visible)} 张有技能名。'],
        ['其他版本',f'{len(extra)} 张网页球员表附加记录，不代表均可抽取或拥有。不同版本不合并，不按真人去重。'],
        ['球员技能',f'{len(skills)} 条卡与技能的关联，{len(owners)} 个不同技能名。独立技能表为另外的 {len(defs)} 项，含非球员专属定义，不等于绑定数。'],
        ['读表优先级','图鉴悬浮提示优先，其次是网页按技能名、位置和卡名解析的效果。不能直接把同名定义分配给所有版本。'],
        ['匹配情况',str(dict(source))+'；'+str(dict(check))],
        ['页面推算','五维取网页 baseAttrs(卡记录)，门槛取 skillReq(卡记录)；不等于账号当前值、满级值，也未通过强化验证。出生日期可能是占位值。'],
        ['效果参数','fx 按页面原字段保留；opp 中正数常代表对手被削弱，方向以悬浮提示为准。dur 和控制时长不是冷却；没有可靠冷却时不推断。'],
        ['边界','仅供资料核对。空白表示来源未给出或不适用。没有保存账户、资产、图片、源程序或比赛实现。'],
        ['青训模板',f'{len(youth)} 种按位置列出的范围模板，区间并非固定实例值。'],
    ]
    book = Workbook()
    book.remove(book.active)
    sizes = {}
    def add(title, labels, widths, rows, frozen='B2'):
        sizes[title]=sheet(book,title,labels.split('|'),widths,rows,frozen)
    add('阅读说明','项目|口径和来源',[22,112],notes)
    for title,rows in [('球员图鉴',visible),('图鉴外版本',extra)]:
        add(title,'球员版本|图鉴分类|页|格|网页品质|位置|评分|技能名|触发|推算门槛|技能效果（提示优先）|提示校验|技能来源|进攻|防守|组织|身体|守门|国籍|俱乐部或系列|生日|英文名|网页ID|原技能名字段|生成标记',
            [31,13,7,7,15,9,9,29,14,12,80,17,21,9,9,9,9,9,17,25,16,29,33,25,12],rows,'C2')
    add('球员技能','球员版本|技能名|网页品质|触发|技能来源|提示校验|图鉴悬浮提示|网页按卡解析|射正 onT|进球 goal|拦截 block|扑救 save|时长 dur|己方 team|对方 opp|控制|控制值|控制时长|受伤 inj|机制 mech|新锐机制 rkMech|完整 fx',
        [32,33,15,14,21,17,78,78,12,12,13,12,12,33,33,11,10,12,25,58,46,65],skills,'C2')
    add('技能定义','定义名|触发|同名卡数|同名关联卡（非归属证明）|定义说明|效果 fx|机制 mech|新锐机制 rkMech',[37,14,13,42,74,54,54,44],dictionary)
    add('青训模板','位置|技能|类别|触发|标识|参数范围|机制范围',[10,22,14,14,23,65,65],youth)
    add('差异核对','球员版本|技能|解析差异|提示校验|图鉴提示|按卡解析|同名定义',[30,30,22,16,62,62,62],exceptions)
    book.save(OUT)
    saved = load_workbook(OUT,read_only=True)
    for name,count in sizes.items():
        assert saved[name].max_row == count+1
        assert not any(cell.data_type == 'f' for row in saved[name] for cell in row)
    saved.close()
    print('回读验证通过', sizes)


if __name__ == '__main__':
    main()
