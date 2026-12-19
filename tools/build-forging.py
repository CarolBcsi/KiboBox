#!/usr/bin/env python3
"""从蓝色星原客户端解包配置生成家园装备锻造数据 assets/data/forging.json。

数据来源（CN/tables）：
  accessory.json / accessory_customed.json / accessory_product.json / accessory_set.json
  drop.json / common_item.json / currency.json / products_material_group.json
  accessory_pet_product.json

用法：
  python tools/build-forging.py [解包目录]
默认解包目录为 D:\\WindowsDev\\蓝色星原数据\\AzurPromiliaData\\CN\\tables。
"""

import collections
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "assets", "data", "forging.json")
DEFAULT_TABLES = r"D:\WindowsDev\蓝色星原数据\AzurPromiliaData\CN\tables"

SLOT_NAMES = {1: "武器", 2: "上衣", 3: "裤子", 4: "耳环", 5: "戒指"}
# 武器由武器台 / 锻造铺制作；防具与饰品由防具台 / 防具铺制作。
SLOT_FACILITIES = {1: "锻造铺", 2: "防具铺", 3: "防具铺", 4: "防具铺", 5: "防具铺"}


def main():
    tables = sys.argv[1] if len(sys.argv) > 1 else DEFAULT_TABLES
    if not os.path.isdir(tables):
        raise SystemExit(f"找不到配置表目录：{tables}")

    def load(name):
        return json.load(open(os.path.join(tables, name), encoding="utf-8"))

    def zh(d, key):
        texts = (d.get("texts") or {}).get("zh-CN") or {}
        return str(texts.get(str(key), key))

    accessory = load("accessory.json")
    customed = load("accessory_customed.json")
    products = load("accessory_product.json")
    sets = load("accessory_set.json")
    drop = load("drop.json")
    common_items = load("common_item.json")
    currencies = load("currency.json")
    material_groups = load("products_material_group.json")
    grade_adjust = load("accessory_pet_product.json")

    acc_by_id = {str(r["id"]): r for r in accessory["rows"]}
    cus_by_id = {str(r["id"]): r for r in customed["rows"]}
    item_by_id = {str(r["id"]): r for r in common_items["rows"]}
    cur_by_id = {str(r["id"]): r for r in currencies["rows"]}
    set_by_id = {str(r["id"]): zh(sets, r.get("name")) for r in sets["rows"]}

    groups = collections.defaultdict(list)
    for r in material_groups["rows"]:
        groups[str(r.get("materialGroupId"))].append(str(r.get("material")))

    drop_by_id = collections.defaultdict(list)
    for r in drop["rows"]:
        drop_by_id[str(r.get("dropId"))].append(r)

    def expand(drop_id, mult=1.0, depth=0):
        """展开随机掉落组，返回 {accessory_customed id: 最终概率(0..1)}。"""
        out = collections.defaultdict(float)
        rows = drop_by_id.get(str(drop_id), [])
        if not rows or depth > 6:
            return out
        total = sum(r.get("weight", 0) for r in rows) or 1
        for r in rows:
            p = mult * r.get("weight", 0) / total
            typ = r.get("type")
            if typ == 27:  # 子掉落组
                for k, v in expand(str(r.get("itemId")), p, depth + 1).items():
                    out[k] += v
            elif typ == 33:  # accessory_customed
                out[str(r.get("itemId"))] += p
        return out

    def parse_material(raw):
        parts = str(raw).split("#")
        if len(parts) < 3:
            return None
        typ, item_id, qty = parts[0], parts[1], float(parts[2])
        if typ == "3":
            row = item_by_id.get(item_id)
            name = zh(common_items, row.get("name")) if row else item_id
        elif typ == "10":
            row = cur_by_id.get(item_id)
            name = zh(currencies, row.get("name")) if row else item_id
        else:
            name = item_id
        return {"name": name, "quantity": qty}

    def parse_materials(raw):
        out = []
        for seg in str(raw or "").split("|"):
            seg = seg.strip()
            if not seg:
                continue
            m = parse_material(seg)
            if m:
                out.append(m)
        return out

    # 装备图标：取 accessory.texture 第一段文件名，转换为 assets/data/equipment 下的 webp。
    def image_path(acc):
        tex = str(acc.get("texture") or "").split(",")[0]
        base = os.path.basename(tex)
        if base.lower().endswith(".png"):
            base = base[:-4] + ".webp"
        elif not base.lower().endswith(".webp"):
            base += ".webp"
        return "/data/equipment/" + base

    # 装备 -> 所属池列表
    equip_pools = collections.defaultdict(list)
    pools = []
    for row in products["rows"]:
        pool_id = int(row["id"])
        result = expand(str(row["dropId"]))
        pool_items = []
        rarity_rates = collections.defaultdict(float)
        for cid, p in result.items():
            cus = cus_by_id.get(cid)
            if not cus:
                continue
            eid = str(cus["accessoryId"])
            acc = acc_by_id.get(eid)
            if not acc:
                continue
            rarity = int(acc.get("rarity") or 0)
            slot = int(acc.get("type") or 0)
            chance = round(p * 100.0, 4)
            entry = {
                "id": eid,
                "name": zh(accessory, acc.get("name")),
                "image": image_path(acc),
                "rarity": rarity,
                "slot": slot,
                "slotName": SLOT_NAMES.get(slot, ""),
                "setName": set_by_id.get(str(acc.get("setId") or "0"), ""),
                "weight": 0,
                "chance": chance,
            }
            pool_items.append(entry)
            rarity_rates[str(rarity)] += chance
            equip_pools[eid].append(
                {
                    "poolId": pool_id,
                    "poolName": zh(products, row.get("name")),
                    "difficulty": int(row.get("difficulty") or 0),
                    "chance": chance,
                    "_cid": cid,
                    "_p": p,
                }
            )
        # 池内条目权重（原始 drop 行的 weight；子池取展开路径上最终条目的权重）
        weight_by_cid = {}
        for cid, p in result.items():
            # 找到包含该 customed 条目的最内层 drop 行权重
            weight_by_cid[cid] = p  # 占位，后面用池内总概率比例表示权重
        total = sum(x["chance"] for x in pool_items) or 1.0
        for x in pool_items:
            # 池内权重：按池内概率归一化到 10000，仅用于展示相对权重
            x["weight"] = int(round(x["chance"] / total * 10000))
        pool_items.sort(key=lambda x: (-x["chance"], x["rarity"], x["name"]))
        mats = parse_materials(row.get("material"))
        mat_groups = []
        for gid in str(row.get("materialSelect") or "").split("|"):
            gid = gid.strip()
            if not gid:
                continue
            gm = [m for m in (parse_material(x) for x in groups.get(gid, [])) if m]
            if gm:
                mat_groups.append({"materials": gm})
        locate_raw = parse_materials(row.get("locateCost"))
        pools.append(
            {
                "id": pool_id,
                "name": zh(products, row.get("name")),
                "difficulty": int(row.get("difficulty") or 0),
                "timeMinutes": float(row.get("time") or 1),
                "materials": mats,
                "materialGroups": mat_groups,
                "locate": locate_raw[0] if locate_raw else None,
                "rarityRates": {k: round(v, 4) for k, v in sorted(rarity_rates.items())},
                "items": pool_items,
            }
        )
    pools.sort(key=lambda x: (x["name"], x["difficulty"], x["id"]))

    # 装备条目
    items = []
    for eid, refs in equip_pools.items():
        acc = acc_by_id[eid]
        rarity = int(acc.get("rarity") or 0)
        slot = int(acc.get("type") or 0)
        refs.sort(key=lambda r: (r["difficulty"], -r["chance"], r["poolId"]))
        pools_out = [
            {
                "poolId": r["poolId"],
                "poolName": r["poolName"],
                "difficulty": r["difficulty"],
                "chance": r["chance"],
            }
            for r in refs
        ]
        desc_key = acc.get("desc")
        desc = zh(accessory, desc_key) if desc_key else ""
        if desc == str(desc_key):
            desc = ""
        items.append(
            {
                "id": eid,
                "name": zh(accessory, acc.get("name")),
                "image": image_path(acc),
                "rarity": rarity,
                "tier": f"{rarity + 1}星",
                "slot": slot,
                "slotName": SLOT_NAMES.get(slot, ""),
                "setName": set_by_id.get(str(acc.get("setId") or "0"), ""),
                "facility": SLOT_FACILITIES.get(slot, "锻造铺"),
                "desc": desc,
                "primaryPoolId": refs[0]["poolId"],
                "pools": pools_out,
            }
        )
    items.sort(key=lambda x: (-x["rarity"], x["slot"], x["name"]))

    adjusts = [
        {
            "score": int(r["id"]),
            "a1": int(r.get("adjust1") or 0),
            "a2": int(r.get("adjust2") or 0),
            "a3": int(r.get("adjust3") or 0),
            "a4": int(r.get("adjust4") or 0),
            "a5": int(r.get("adjust5") or 0),
        }
        for r in sorted(grade_adjust["rows"], key=lambda r: int(r["id"]))
    ]

    payload = {
        "source": "AzurPromiliaData CN 3217420: accessory / accessory_product / drop / accessory_customed / accessory_pet_product",
        "dataVersion": "国服公测 1.0.0.30（资源 3217420）",
        "count": len(items),
        "items": items,
        "pools": pools,
        "gradeAdjust": adjusts,
    }
    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    with open(OUT, "w", encoding="utf-8", newline="\n") as f:
        json.dump(payload, f, ensure_ascii=False, indent=2)
        f.write("\n")
    print(f"写出 {OUT}: {len(items)} 件装备, {len(pools)} 个配方池, {len(adjusts)} 档评分调整")
    by_rar = collections.Counter(x["rarity"] for x in items)
    by_slot = collections.Counter(x["slotName"] for x in items)
    print("稀有度:", dict(by_rar), "部位:", dict(by_slot))


if __name__ == "__main__":
    main()
