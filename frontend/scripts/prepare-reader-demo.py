"""Build the public Bangumi catalog snapshot and cache its cover thumbnails."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import re
import subprocess
import tempfile
import time
import unicodedata

FRONTEND = Path(__file__).resolve().parents[1]
CACHE = FRONTEND.parent / ".cache" / "reader-demo"
SNAPSHOT = FRONTEND / "src" / "shelf-preview" / "catalog.json"
USER_AGENT = "NowenReader/1.0 (+https://github.com/cropflre/nowen-reader)"
# Bangumi credits Liu Cixin in the synopsis for the trilogy, outside the author field.
AUTHOR_CREDITS = {90411: "刘慈欣"}
GENRES = "科幻 奇幻 冒险 悬疑 推理 恋爱 校园 日常 运动 热血 战斗 历史 穿越 青春 治愈 搞笑 恐怖 反乌托邦 百合 机战 职场 文学 武侠".split()
EDITION = re.compile(r"\s*[（(【\[].*[）)】\]]\s*$|\s*(完全版|新装版|豪华版|文庫版|文库版|愛蔵版|爱藏版|新版|復刻版|复刻版|単行本)$", re.I)


def fetch(url, path):
    path.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run([
        "curl", "--silent", "--show-error", "--fail", "--location", "--retry", "2",
        "--max-time", "20", "--user-agent", USER_AGENT, "--output", str(path), url,
    ], check=True, capture_output=True)


def thumbnail(book):
    target = CACHE / "covers" / f'{book["id"]}.webp'
    if target.is_file():
        return True
    target.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=target.parent) as directory:
        source = Path(directory) / "original"
        converted = source.with_suffix(".webp")
        try:
            fetch(book["cover"], source)
            subprocess.run([
                "cwebp", "-quiet", "-resize", "360", "0", "-q", "82",
                str(source), "-o", str(converted),
            ], check=True, capture_output=True)
            converted.replace(target)
            return True
        except subprocess.CalledProcessError as error:
            print(f'Cover {book["id"]}: {error.stderr.decode(errors="replace").strip()}', flush=True)
            return False


def select(category, kind):
    books = []
    seen = set()
    for offset in range(0, 300, 50):
        path = CACHE / "source" / f"{category}-{offset}.json"
        if not path.exists():
            fetch(f"https://api.bgm.tv/v0/subjects?type=1&cat={category}&series=true&sort=rank&limit=50&offset={offset}", path)
            time.sleep(0.35)
        candidates = []
        for item in json.loads(path.read_text())["data"]:
            rank = item["rating"]["rank"]
            cover = item["images"]["common"]
            title = item["name_cn"].strip() or item["name"].strip()
            key = re.sub(r"[\W_]+", "", EDITION.sub("", unicodedata.normalize("NFKC", title)).casefold())
            if item["nsfw"] or not rank or not re.search(r"^https://lain\.bgm\.tv/.*pic/cover/[a-z]/\w{2}/\w{2}/\d+", cover or "") or key in seen:
                continue
            fields = {field["key"]: field["value"].strip() for field in item["infobox"] if isinstance(field["value"], str)}
            author = fields.get("作者") or " / ".join(dict.fromkeys(filter(None, (
                fields.get("原作"), fields.get("作画") or fields.get("作画者"), fields.get("著者"),
            ))))
            author = author or AUTHOR_CREDITS.get(item["id"])
            if not all((author, fields.get("出版社"), item["date"], item["summary"].strip())):
                continue
            seen.add(key)
            aliases = [alias["v"].strip() for field in item["infobox"]
                       if field["key"] == "别名" and isinstance(field["value"], list)
                       for alias in field["value"] if isinstance(alias.get("v"), str)]
            tags = [tag["name"] for tag in item["tags"] if tag["name"] in GENRES][:5]
            summary = item["summary"].strip()
            candidates.append({
                "id": item["id"], "type": kind, "title": title, "originalTitle": item["name"],
                "aliases": list(dict.fromkeys(aliases))[:8], "author": author, "publisher": fields["出版社"],
                "published": item["date"], "description": summary[:280].rstrip() + ("…" if len(summary) > 280 else ""),
                "genres": tags, "score": item["rating"]["score"], "rank": rank, "cover": cover,
            })
            if len(books) + len(candidates) == 100:
                break
        with ThreadPoolExecutor(max_workers=8) as pool:
            books.extend(book for book, ok in zip(candidates, pool.map(thumbnail, candidates)) if ok)
        print(f"{kind}: {len(books)}/100", flush=True)
        if len(books) == 100:
            return books
    raise RuntimeError(f"{kind}: only {len(books)} eligible books")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--refresh", action="store_true", help="fetch a new ranked snapshot")
    args = parser.parse_args()
    if args.refresh:
        for path in (CACHE / "source").glob("*.json"):
            path.unlink()
        comics = select(1001, "comic")
        novels = select(1002, "novel")
        books = [book for group in zip(comics, novels) for book in group]
        SNAPSHOT.write_text("[\n" + ",\n".join(json.dumps(book, ensure_ascii=False) for book in books) + "\n]\n")
    else:
        books = json.loads(SNAPSHOT.read_text())
        with ThreadPoolExecutor(max_workers=8) as pool:
            if not all(list(pool.map(thumbnail, books))):
                raise SystemExit("Some catalog covers could not be prepared.")
    print(f"{len(books)} verified cover thumbnails ready.", flush=True)


if __name__ == "__main__":
    main()
