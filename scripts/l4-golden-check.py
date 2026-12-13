#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""L4 golden 基准自检：规格五节 vs SKILL.md 五节（字节级）+ 分层残留扫描。

用途：规格或 `SKILL.md` 改动后、本次判定之前，先跑一遍自检，确认
  1) 基准五节仍是「4 空 1 差异」（§3.3 / §6 / §7.1 / §8 全空；§3.1 仅差 D-03 说明句）；
  2) **用户可见输出层逐字零差异**（§3.3 `note` 列 / §6 话术正文 / §7.1 行为表 / §8 两个 golden 块）；
  3) §6「来源」列的「PRD §x.y 逐字」标记两侧一致（**三方对正的开关**，删了就断）；
  4) 实现物 `SKILL.md` 内无仓库路径 / 上游版本号 / commit sha / 测试用例号残留。

⚠️ 本脚本是**自检**，**不是 L4 复跑** —— L4 判定（含 36 条逐条断言与三方对正）由测试侧独立执行。
用法：``python3 -I scripts/l4-golden-check.py``（退出码 0 = 全通过）。
"""
import io
import re
import sys
import difflib

import os
REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SPEC = REPO + "/docs/spec/skill-flight-price-planner.md"
SKILL = REPO + "/skills/flight-price-planner/SKILL.md"
PRD = REPO + "/docs/spec/prd-flight-mcp.md"

fail = []


def rd(p):
    with io.open(p, encoding="utf-8") as f:
        return f.read()


def chapter(text, num):
    lines, out, on = text.split("\n"), [], False
    for ln in lines:
        if re.match(r"^##\s+%s[.．\s]" % re.escape(num), ln):
            on = True
        elif re.match(r"^##\s", ln):
            on = False
        if on:
            out.append(ln)
    return "\n".join(out).rstrip("\n")


def subsec(text, num):
    lines, out, on = text.split("\n"), [], False
    for ln in lines:
        if re.match(r"^###\s+%s[.．\s]" % re.escape(num), ln):
            on = True
        elif re.match(r"^#{2,3}\s", ln):
            on = False
        if on:
            out.append(ln)
    return "\n".join(out).rstrip("\n")


def report(name, ok, detail=""):
    print("  [%s] %s%s" % ("OK " if ok else "FAIL", name, ("  — " + detail) if detail else ""))
    if not ok:
        fail.append(name)


spec, skill, prd = rd(SPEC), rd(SKILL), rd(PRD)
slines = skill.split("\n")

GOLDEN_CH = ["6", "8"]
GOLDEN_SUB = ["3.1", "3.3", "7.1"]

print("== A5 基准五节：规格（当前工作树）vs SKILL.md（当前工作树）==")
diffs = []
for k in GOLDEN_CH:
    a, b = chapter(spec, k), chapter(skill, k)
    same = a == b
    print("  [%s] §%-4s spec=%dB skill=%dB" % ("OK " if same else "DIFF", k, len(a.encode()), len(b.encode())))
    if not same:
        diffs.append(k)
        for d in list(difflib.unified_diff(a.split("\n"), b.split("\n"), "spec", "skill", lineterm="", n=1))[:40]:
            print("      " + d)
for k in GOLDEN_SUB:
    a, b = subsec(spec, k), subsec(skill, k)
    same = a == b
    print("  [%s] §%-4s spec=%dB skill=%dB" % ("OK " if same else "DIFF", k, len(a.encode()), len(b.encode())))
    if not same:
        diffs.append(k)
        for d in list(difflib.unified_diff(a.split("\n"), b.split("\n"), "spec", "skill", lineterm="", n=1))[:40]:
            print("      " + d)

report("§3.3 / §6 / §7.1 / §8 逐字节相同", not (set(diffs) - {"3.1"}), "差异节：%s" % (diffs or "无"))
report("§3.1 仅差 D-03 说明句（规格有、实现物无）", diffs == ["3.1"],
       "预期：规格 §3.1 多一行 TC-AC9-1 超集说明句")

# §3.1 差异行必须只含那一句
if diffs == ["3.1"]:
    a, b = subsec(spec, "3.1").split("\n"), subsec(skill, "3.1").split("\n")
    only_spec = [x for x in a if x not in b]
    only_skill = [x for x in b if x not in a]
    report("§3.1 多出的仅 1 行且含 TC-AC9-1", len(only_spec) == 1 and "TC-AC9-1" in only_spec[0],
           "多出 %d 行" % len(only_spec))
    report("§3.1 实现物未多出任何行", not only_skill, "多出 %d 行" % len(only_skill))

print()
print("== A5b 三方对正开关：§6「来源」列的「PRD §x.y 逐字」标记 ==")
mark = re.findall(r"PRD §[\d.]+ 逐字", chapter(spec, "6"))
mark2 = re.findall(r"PRD §[\d.]+ 逐字", chapter(skill, "6"))
report("两侧标记数一致且非零", mark == mark2 and len(mark) > 0, "规格 %d 处 / 实现物 %d 处" % (len(mark), len(mark2)))

print()
print("== A6 用户可见输出层：逐字零差异 ==")
# §3.3 的 note 列（第 4 格的反引号内容）
def note_col(text):
    out = []
    for ln in subsec(text, "3.3").split("\n"):
        if ln.startswith("| `"):
            cells = [c.strip() for c in ln.strip().strip("|").split("|")]
            m = re.findall(r"「([^」]*)」", cells[4]) if len(cells) > 4 else []
            out.extend(m)
    return out


report("§3.3 各渠道 note 逐字一致", note_col(spec) == note_col(skill), "%d 条" % len(note_col(spec)))
# §6 逐字话术正文（引号内）
def quoted(text):
    return re.findall(r"「([^」]*)」", chapter(text, "6"))
report("§6 引号内话术正文逐字一致", quoted(spec) == quoted(skill), "%d 段" % len(quoted(spec)))
# §8 golden 块
report("§8 两个 golden 块逐字一致", chapter(spec, "8") == chapter(skill, "8"))
# §7.1 行为表主体：去掉表下注后的表格行
def t71(text):
    out = []
    for ln in subsec(text, "7.1").split("\n"):
        if ln.startswith("|") or ln.startswith(">"):
            out.append(ln)
    return out


report("§7.1 行为表 + 表下注逐字一致", t71(spec) == t71(skill), "%d 行" % len(t71(spec)))

print()
print("== A1–A3 全文件残留扫描（含基准区）==")
RES = [
    ("A1 仓库相对路径 / 仓库文件名",
     r"(docs/|reference/|internal/|\.claude/|cmd/|go\.mod|skills/|prd-flight-mcp|skill-flight-price-planner\.md|step1-symbol-inventory)"),
    ("A2 上游版本号 / commit hash",
     r"(v[0-9]+\.[0-9]+|当前 v[0-9]|commit\s+`?[0-9a-f]{7,40}`?)"),
    ("A3 内部测试用例号（TC-…）",
     r"(TC-AC\d|TC-[A-Z]{2,}-?\d)"),
]
for title, rx in RES:
    hs = [(i, ln.strip()) for i, ln in enumerate(slines, 1) if re.search(rx, ln)]
    for i, l in hs:
        print("      L%d: %s" % (i, l[:170]))
    report(title + "：全文件 0 处", not hs, "%d 处" % len(hs))

print()
print("== A7 验收编号：只允许「PRD §9 AC-x」可导航形态 ==")
acs = [(i, ln.strip()) for i, ln in enumerate(slines, 1) if re.search(r"AC-\d", ln)]
for i, l in acs:
    print("      L%d: %s" % (i, l[:170]))
bad = [(i, l) for i, l in acs if not re.search(r"PRD §9\s+AC-\d", l)]
report("每处 AC-x 均带「PRD §9」前缀", not bad, "%d 处 / 违规 %d 处" % (len(acs), len(bad)))
report("无「版本号 + 编号」形态", not re.search(r"v[0-9]+\.[0-9]+\s+AC-\d", skill))

print()
print("== A8 口径对 PRD 一致（逐字节抽样）==")
# PRD §5.2 阈值表 10 行 → SKILL.md 附录 A
prd_thr = []
in_thr = False
for ln in prd.split("\n"):
    if re.match(r"^###\s+5\.2", ln):
        in_thr = True
    elif in_thr and re.match(r"^#{2,3}\s", ln):
        break
    elif in_thr and ln.startswith("| R-"):
        prd_thr.append(ln)
skill_a = skill
thr_ok = all(t in skill_a for t in prd_thr)
report("R-1..R-10 阈值表 10 行逐字见于 SKILL.md", thr_ok, "%d 行" % len(prd_thr))

# PRD §3.2 各渠道固定值表 → SKILL.md §12.2 B.2
prd_fixed = []
in32 = False
for ln in prd.split("\n"):
    if re.match(r"^###\s+3\.2", ln):
        in32 = True
    elif in32 and re.match(r"^#{2,3}\s", ln):
        break
    elif in32 and re.match(r"^\| `(fliggy_domestic|qunar_lowprice|qunar_list|fliggy_intl_calendar|fliggy_intl_detail)`", ln):
        prd_fixed.append(ln)
fixed_ok = []
for t in prd_fixed:
    cells = [c.strip() for c in t.strip().strip("|").split("|")]
    cid = re.findall(r"`([^`]+)`", cells[0])[0]
    note = re.findall(r"「([^」]*)」", cells[4])
    ok = cid in skill and (not note or note[0] in skill)
    fixed_ok.append((cid, ok, note[0] if note else ""))
for cid, ok, nt in fixed_ok:
    report("渠道 %s 固定值与 note 在包内" % cid, ok, nt[:60])

print()
print("== A9 PRD §3.2 comparable 字段行已订正 ==")
row = [ln for ln in prd.split("\n") if ln.startswith("| `comparable` |")]
ok = bool(row) and 'priceBasis != "tax_unknown"' in row[0] and 'priceBasis == "tax_included")`' not in row[0]
report("字段行公式 = v1.18 新公式", ok, (row[0][:120] if row else "未找到"))

print()
print("== A10 规格 §12 存在且与实现物不矛盾 ==")
report("规格含 §12 交付形态节", "## 12. skill 包的交付形态与自包含要求" in spec)
report("规格 §12.3 声明包内不引用具体 AC/TC 编号", "本文件 §9 的 SP ↔ TC 映射" in spec)
report("实现物 AC-x 均带 PRD §9 前缀", not [x for x in acs if not re.search(r"PRD §9\s+AC-\d", x[1])])
report("实现物无上游版本号", not re.search(r"v[0-9]+\.[0-9]+", skill))

print()
print("RESULT:", "PASS" if not fail else "FAIL: " + ", ".join(fail))
sys.exit(1 if fail else 0)
