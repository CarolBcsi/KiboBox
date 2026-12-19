#!/usr/bin/env python3
"""补齐 assets/data/forging.json 中装备的 128x128 图标。

图标从 promilia.wiki 的装备详情 JSON 读取 image.url 后下载并转成 webp。
已有文件会跳过；失败的条目会汇总打印，UI 对缺失图标会退回首字占位。

用法：python tools/fetch-equipment-icons.py
"""

import gzip
import io
import json
import os
import time
import urllib.request

from PIL import Image

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FORGING = os.path.join(ROOT, "assets", "data", "forging.json")
ICON_DIR = os.path.join(ROOT, "assets", "data", "equipment")
CACHE_DIR = os.path.join(os.environ.get("TEMP", "."), "kogyoku-equip-icons")
UA = "Mozilla/5.0 KogyokuBox/0.1 (+equipment-icons)"


def fetch(url, timeout=30):
    req = urllib.request.Request(url, headers={"User-Agent": UA})
    return urllib.request.urlopen(req, timeout=timeout).read()


def main():
    os.makedirs(ICON_DIR, exist_ok=True)
    os.makedirs(CACHE_DIR, exist_ok=True)
    items = json.load(open(FORGING, encoding="utf-8"))["items"]
    missing = {}
    for it in items:
        fn = os.path.basename(it["image"])
        if fn and not os.path.exists(os.path.join(ICON_DIR, fn)):
            missing.setdefault(fn, it["id"])
    print(f"需要补齐 {len(missing)} 个装备图标")
    failed = []
    for idx, (fn, eid) in enumerate(sorted(missing.items()), 1):
        target = os.path.join(ICON_DIR, fn)
        detail_cache = os.path.join(CACHE_DIR, f"{eid}.json")
        try:
            if os.path.exists(detail_cache):
                detail = json.load(open(detail_cache, encoding="utf-8"))
            else:
                raw = fetch(f"https://promilia.wiki/content/v2/details/equipment/{eid}.json.gz")
                detail = json.loads(gzip.decompress(raw).decode("utf-8"))
                json.dump(detail, open(detail_cache, "w", encoding="utf-8"), ensure_ascii=False)
            img_url = (detail.get("image") or {}).get("url") or ""
            if img_url.startswith("/"):
                img_url = "https://promilia.wiki" + img_url
            if not img_url:
                raise RuntimeError("no image url")
            data = fetch(img_url)
            im = Image.open(io.BytesIO(data)).convert("RGBA")
            # 保持原比例居中裁成正方形后缩放到 128
            w, h = im.size
            side = min(w, h)
            im = im.crop(((w - side) // 2, (h - side) // 2, (w + side) // 2, (h + side) // 2))
            im = im.resize((128, 128), Image.Resampling.LANCZOS)
            im.save(target, "WEBP", quality=92, method=6)
            if idx % 10 == 0:
                print(f"  {idx}/{len(missing)} 已下载")
            time.sleep(0.08)
        except Exception as e:
            failed.append((fn, eid, str(e)))
    print(f"完成：成功 {len(missing) - len(failed)}，失败 {len(failed)}")
    for row in failed[:20]:
        print("  FAIL", row)


if __name__ == "__main__":
    main()
