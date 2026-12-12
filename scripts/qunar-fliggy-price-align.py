#!/usr/bin/env python3
# scripts/qunar-fliggy-price-align.py —— 飞猪国内含税口径 V2 的跨渠道对齐分析。
#
# # 这份脚本解决什么问题
#
# 飞猪国内 `fliggy_domestic` 的含税口径要销账，判据是
# `docs/fliggy-price-basis.md` 的「V1 与 V2 两条都成立才下结论」：
#
#   - V1（同渠道同源双字段对照）：同航班的 `price` 与 `buildPrice` 对照 ——
#     已于 2026-12-06 实测（57/57 条 `price > buildPrice`，差值 190~1980 元）。
#   - V2（外部标尺对照）：拿一个**已确证是票面价**的数，对照飞猪 `price` ——
#     判别式是「`price` ≈ 票面价 + 税费 ⇒ 含税；`price` ≈ 票面价 ⇒ 不含税」。
#
# V2 的「票面价」标尺用**去哪儿列表价**：
# 去哪儿列表价 == 详情页 `barePrice` == **票面价** 这条链已于 2026-12-07/12-09 销账
# （见 `docs/qunar-list-price-basis.md` 与 `docs/qunar-lowprice-price-basis.md`）。
# ⇒ 两个渠道同一天同一条航班的票价差，就是「税费 + 两渠道票价口径差」的合成量。
#
# # 为什么需要这份脚本
#
# 手工比对两个渠道上百条报价，既容易算错，也没法在「同一次采样」的口径下复现。
# 这份脚本做三件事，且**只输出到 stdout、不落盘**：
#   1. 按航班号对齐两个渠道的报价（去哪儿列表价 ↔ 飞猪 `price` / `buildPrice`）；
#   2. 给出三组差值的分布与众数（对齐率、逐条差值、分桶直方图）；
#   3. 把差值与调用方给定的**预期税费偏移**比对，给出判别结论（判不出就如实说判不出）。
#
# # 用法
#
#   scripts/qunar-fliggy-price-align.py --in <payload.json> [--in <payload2.json> ...]
#       [--expected-tax 850,1550] [--date YYYY-MM-DD] [--bucket 50]
#
#   --in 接受 `scripts/mcp-batch.sh --json` 的输出（一行一个 JSON payload），
#         也接受整个文件里含多个 payload（逐行解析）。
#   --expected-tax 是**预期税费偏移量**（元），例如「机建 50 + 燃油 800 = 850」。
#         不传就只给分布、不给结论（脚本不自带税费政策常量 —— 那是外部公开政策，
#         由调用方按当次航线的航段距离填进来）。
#
# # 纪律
#
#   - **真实报价不落盘**：本脚本只读文件、只写 stdout；报告进仓库时按仓库纪律
#     只记键名 / 类型 / 条数 / 量级（见 `docs/qunar-list-price-basis.md` 开头的纪律段）。
#   - 判不出就说判不出：差值分布既不贴近 0 也不贴近预期税费时，结论是
#     「不成立（无法确证）」，不是「取个中间值当结论」。
#   - 样本量小的结论只能限定在样本内，脚本会把样本量打在结论里。
#
# 用法见上；改判据口径请连带改 `docs/fliggy-price-basis.md`，不要只改这里。

import argparse
import json
import re
import sys
from collections import Counter, defaultdict

# 航班号归一：去哪儿的 flightCode 与飞猪的 flightNo 形态可能不同
#（例如带航司全名前缀、或带空格），统一抽成「航司二字码 + 数字」的形式。
FLIGHT_RE = re.compile(r"([A-Z]{2})\s*0*([0-9]{1,4})")

# 渠道 go_id（与 internal/channelid 一致）。
CH_QUNAR_LIST = "qunar_list"
CH_FLIGGY_DOMESTIC = "fliggy_domestic"


def normalize_flight_no(raw):
    """把航班号归一成 "MU5138" 这样的形式；取不到返回空串。

    取不到就返回空串而不是瞎猜 —— 对齐率低就说明两边的航班号口径不同，
    那本身是要报告的结论，不是要掩盖的失败。
    """
    if not raw:
        return ""
    text = str(raw).upper().replace("-", "").replace(" ", "")
    m = FLIGHT_RE.search(text)
    if not m:
        return ""
    return "%s%s" % (m.group(1), m.group(2))


def money(value):
    """金额取整到分（上游给的是元，最多两位小数）。取不到返回 None。

    ⚠️ **本脚本内部一律用「分」做金额运算**（与 internal/price 的口径一致）；
    对外的参数（--expected-tax / --tolerance / --bucket）用「元」，
    边界处必须显式换算 —— 单位混用过一次，判别直接失真。
    """
    if value is None:
        return None
    try:
        return int(round(float(value) * 100))
    except (TypeError, ValueError):
        return None


def yuan_to_cents(value):
    """元 → 分（参数边界的唯一换算点）。"""
    return int(round(float(value) * 100))


def load_payloads(paths):
    """从若干文件里读出所有 payload（每行一个 JSON，或整个文件一个 JSON）。"""
    payloads = []
    for path in paths:
        try:
            with open(path, encoding="utf-8") as fh:
                raw = fh.read()
        except OSError as err:
            print("读不到文件 %s：%s" % (path, err), file=sys.stderr)
            continue
        # 先按整份 JSON 试一次（数组 / 单个对象），失败再逐行试。
        try:
            doc = json.loads(raw)
        except json.JSONDecodeError:
            doc = None
        if isinstance(doc, list):
            payloads.extend(x for x in doc if isinstance(x, dict))
            continue
        if isinstance(doc, dict):
            payloads.append(doc)
            continue
        for line in raw.splitlines():
            line = line.strip()
            if not line:
                continue
            try:
                obj = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(obj, dict):
                payloads.append(obj)
    return payloads


def collect_quotes(payloads, date_filter):
    """把 payload 里的报价按渠道归拢。

    返回 (qunar_by_flight, fliggy_by_flight, stats)：
    两个字典都是「归一航班号 → 报价列表」（同一航班号可能有多条报价）。
    """
    qunar = defaultdict(list)
    fliggy = defaultdict(list)
    stats = {
        "payloads": len(payloads),
        "ok_payloads": 0,
        "failed_payloads": 0,
        "quotes_total": 0,
        "qunar_quotes": 0,
        "fliggy_quotes": 0,
        "skipped_no_flightno": 0,
        "skipped_no_price": 0,
        "skipped_other_channel": 0,
        "skipped_date_mismatch": 0,
    }
    for payload in payloads:
        if payload.get("ok") is False:
            stats["failed_payloads"] += 1
            continue
        stats["ok_payloads"] += 1
        data = payload.get("data") or {}
        quotes = data.get("quotes") or []
        for quote in quotes:
            if not isinstance(quote, dict):
                continue
            stats["quotes_total"] += 1
            channel = quote.get("channel") or ""
            if channel not in (CH_QUNAR_LIST, CH_FLIGGY_DOMESTIC):
                stats["skipped_other_channel"] += 1
                continue
            if date_filter and quote.get("date") != date_filter:
                stats["skipped_date_mismatch"] += 1
                continue
            flight = normalize_flight_no(quote.get("flightNo"))
            if not flight:
                stats["skipped_no_flightno"] += 1
                continue
            price = money(quote.get("totalPrice"))
            if price is None:
                stats["skipped_no_price"] += 1
                continue
            item = {
                "flight": flight,
                "price": price,
                "build": money(quote.get("buildPrice")),
                "cabin": quote.get("cabin"),
                "stops": quote.get("stops"),
                "date": quote.get("date"),
                "kind": quote.get("kind"),
                "priceBasis": quote.get("priceBasis"),
                "comparable": quote.get("comparable"),
            }
            if channel == CH_QUNAR_LIST:
                qunar[flight].append(item)
                stats["qunar_quotes"] += 1
            else:
                fliggy[flight].append(item)
                stats["fliggy_quotes"] += 1
    return qunar, fliggy, stats


def align(qunar, fliggy):
    """按归一航班号对齐两个渠道。

    对齐规则：同一航班号两侧各取**价格最低**的一条（同一渠道同一航班多条报价时，
    取最低价最接近「这条航班能买到的最低价」，避免被高价重复报价拉偏）。
    """
    rows = []
    for flight in sorted(set(qunar) & set(fliggy)):
        q = min(qunar[flight], key=lambda x: x["price"])
        f = min(fliggy[flight], key=lambda x: x["price"])
        rows.append({
            "flight": flight,
            "qunar_price": q["price"],
            "fliggy_price": f["price"],
            "fliggy_build": f["build"],
            # d1：飞猪到手价 − 去哪儿票面价（外部标尺差）
            "d1": f["price"] - q["price"],
            # d2：飞猪到手价 − 飞猪舱位基准价（同渠道双字段差，V1 的量）
            "d2": (f["price"] - f["build"]) if f["build"] is not None else None,
            "cabin": q.get("cabin"),
        })
    return rows


def histogram(values, bucket):
    """按 bucket 元分桶计数，返回 [(桶下沿, 条数)]（按桶下沿升序）。"""
    counter = Counter()
    for v in values:
        counter[int(v // bucket) * bucket] += 1
    return sorted(counter.items())


def mode(values):
    """众数（值, 次数）。并列时取较小值，保证输出稳定。"""
    if not values:
        return (None, 0)
    counter = Counter(values)
    best = max(counter.items(), key=lambda kv: (kv[1], -abs(kv[0])))
    return best


def judge(rows, expected_tax_cents, tolerance_cents):
    """给判别结论。

    判别式（`docs/fliggy-price-basis.md` 的 V2）：
      - 飞猪 `price` ≈ 票面价 + 税费 ⇒ **含税**
      - 飞猪 `price` ≈ 票面价 ⇒ **不含税**
    判不出（差值既不贴近 0、也不贴近预期税费）⇒ **无法确证**，维持 `tax_unknown`。

    参数单位是**分**（与 d1 一致）；调用方负责在边界换算。
    """
    d1s = [r["d1"] for r in rows]
    if not d1s:
        return "无法确证", "没有可对齐的航班（对齐率 0）⇒ 无样本可比"

    near_zero = sum(1 for v in d1s if abs(v) <= tolerance_cents)
    zero_ratio = near_zero / len(d1s)

    if not expected_tax_cents:
        return "无法确证", ("已给出差值分布但未给预期税费偏移 ⇒ 不下判断"
                           "（差值贴近 0 的占比 %.1f%%）" % (zero_ratio * 100))

    hit_any = []
    for tax in expected_tax_cents:
        hits = sum(1 for v in d1s if abs(abs(v) - tax) <= tolerance_cents)
        hit_any.append((tax, hits, hits / len(d1s)))
    best_tax, best_hits, best_ratio = max(hit_any, key=lambda t: (t[2], -t[0]))

    # 判别阈值：多数样本（≥60%）落在某一簇里，才算「成立」。
    if best_ratio >= 0.6:
        return "含税", ("%.1f%% 的对齐样本差值贴近预期税费 %d 元（±%d）⇒ "
                       "飞猪到手价 = 票面价 + 税费"
                       % (best_ratio * 100, best_tax / 100.0, tolerance_cents / 100.0))
    if zero_ratio >= 0.6:
        return "不含税", ("%.1f%% 的对齐样本差值贴近 0（±%d）⇒ 飞猪到手价 = 票面价"
                          % (zero_ratio * 100, tolerance_cents / 100.0))
    return "无法确证", ("差值既不贴近 0（占比 %.1f%%）也不贴近预期税费（最高 %.1f%%）"
                        "⇒ 两渠道票价口径差主导，V2 不成立"
                        % (zero_ratio * 100, best_ratio * 100))


def main(argv):
    parser = argparse.ArgumentParser(description="飞猪 V2 跨渠道对齐分析")
    parser.add_argument("--in", dest="inputs", action="append", required=True,
                        help="mcp-batch --json 的输出文件（可重复）")
    parser.add_argument("--date", default="", help="只取这一天的报价（YYYY-MM-DD）")
    parser.add_argument("--expected-tax", default="",
                        help="预期税费偏移量（元），逗号分隔，例如 850,1550")
    parser.add_argument("--bucket", type=int, default=50, help="直方图分桶宽度（元）")
    parser.add_argument("--tolerance", type=int, default=10,
                        help="判别容差（元），默认 10")
    args = parser.parse_args(argv)

    expected_tax = []
    for token in args.expected_tax.split(","):
        token = token.strip()
        if token:
            expected_tax.append(yuan_to_cents(token))
    tolerance_cents = yuan_to_cents(args.tolerance)
    bucket_cents = yuan_to_cents(args.bucket)

    payloads = load_payloads(args.inputs)
    qunar, fliggy, stats = collect_quotes(payloads, args.date)
    rows = align(qunar, fliggy)

    common = set(qunar) & set(fliggy)
    align_ratio = (len(common) / float(len(set(qunar) | set(fliggy)))) if (qunar or fliggy) else 0.0

    print("== 输入概况 ==")
    for key in ("payloads", "ok_payloads", "failed_payloads", "quotes_total",
                "qunar_quotes", "fliggy_quotes", "skipped_other_channel",
                "skipped_no_flightno", "skipped_no_price", "skipped_date_mismatch"):
        print("  %-24s %s" % (key, stats[key]))
    print("  %-24s %s" % ("去哪儿唯一航班数", len(qunar)))
    print("  %-24s %s" % ("飞猪唯一航班数", len(fliggy)))
    print("  %-24s %s" % ("可对齐航班数", len(common)))
    print("  %-24s %.1f%%" % ("对齐率", align_ratio * 100))

    if not rows:
        print("\n== 结论 ==\n  无法确证：没有可对齐的航班。")
        return 0

    d1s = [r["d1"] for r in rows]
    d2s = [r["d2"] for r in rows if r["d2"] is not None]
    print("\n== 差值分布（d1 = 飞猪到手价 − 去哪儿票面价）==")
    print("  样本 %d 条；min %+.2f / max %+.2f / 均值 %+.2f"
          % (len(d1s), min(d1s) / 100.0, max(d1s) / 100.0, (sum(d1s) / float(len(d1s))) / 100.0))
    mode_value, mode_count = mode(d1s)
    print("  众数 %+.2f 元（%d 条，占 %.1f%%）"
          % (mode_value / 100.0, mode_count, mode_count * 100.0 / len(d1s)))
    print("  分桶直方图（%d 元一桶）：" % args.bucket)
    for low, count in histogram(d1s, bucket_cents):
        print("    [%+7.0f, %+7.0f)  %s" % (low / 100.0, (low + bucket_cents) / 100.0,
                                             "#" * min(count, 60)))

    if d2s:
        print("\n== 差值分布（d2 = 飞猪到手价 − 飞猪舱位基准价，V1 的量）==")
        print("  样本 %d 条；min %+.2f / max %+.2f / 均值 %+.2f"
              % (len(d2s), min(d2s) / 100.0, max(d2s) / 100.0,
                 (sum(d2s) / float(len(d2s))) / 100.0))
        mode_value, mode_count = mode(d2s)
        print("  众数 %+.2f 元（%d 条，占 %.1f%%）"
              % (mode_value / 100.0, mode_count, mode_count * 100.0 / len(d2s)))

    verdict, reason = judge(rows, expected_tax, tolerance_cents)
    print("\n== 结论 ==")
    print("  V2 判别：%s" % verdict)
    print("  依据：%s" % reason)
    print("  样本量 %d 条（结论仅在本样本与本航线本日期内成立）" % len(rows))
    print("\n== 逐条明细（供人工复核；真实金额不进仓库文档）==")
    print("  航班      去哪儿票面价   飞猪到手价   飞猪基准价   d1      d2")
    for row in rows:
        build = ("%9.2f" % (row["fliggy_build"] / 100.0)
                 if row["fliggy_build"] is not None else "        -")
        d2 = ("%+7.2f" % (row["d2"] / 100.0)) if row["d2"] is not None else "      -"
        print("  %-9s %11.2f %11.2f %s %+7.2f %s"
              % (row["flight"], row["qunar_price"] / 100.0, row["fliggy_price"] / 100.0,
                 build, row["d1"] / 100.0, d2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
