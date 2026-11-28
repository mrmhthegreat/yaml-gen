#!/usr/bin/env python3
"""Build the yaml-gen documentation site into ./site.

    pip install markdown pygments jinja2
    python scripts/build-docs.py            # build
    python scripts/build-docs.py --serve    # build and serve on :8000

Inputs
  docs/content/*.md      documentation pages (front matter: title, description)
  docs/templates/*.html  page layouts
  docs/assets/*          CSS / JS / images, copied as-is
  web/docs.html          interactive configuration reference (copied to /reference/)
"""
from __future__ import annotations

import argparse
import functools
import http.server
import json
import re
import shutil
import socketserver
import sys
from pathlib import Path

import markdown
from jinja2 import Environment, FileSystemLoader, select_autoescape
from pygments.formatters import HtmlFormatter

ROOT = Path(__file__).resolve().parent.parent
DOCS = ROOT / "docs"
OUT = ROOT / "site"
REPO = "https://github.com/mrmhthegreat/yaml-gen"

# Sidebar structure: (section title, [page slugs]). "index" is the docs home.
NAV = [
    ("Getting started", ["index", "installation", "quickstart"]),
    ("Core concepts", ["how-it-works", "configuration", "models", "validation"]),
    ("Guides", ["recipes", "frameworks", "studio", "troubleshooting"]),
    ("Reference", ["cli", "dependency-matrix"]),
    ("Project", ["architecture", "contributing", "releasing"]),
]


def parse_front_matter(text: str) -> tuple[dict[str, str], str]:
    meta: dict[str, str] = {}
    if text.startswith("---\n"):
        end = text.index("\n---\n", 4)
        for line in text[4:end].splitlines():
            if ":" in line:
                k, v = line.split(":", 1)
                meta[k.strip()] = v.strip()
        text = text[end + 5 :]
    return meta, text


def make_md() -> markdown.Markdown:
    return markdown.Markdown(
        extensions=["fenced_code", "tables", "toc", "admonition", "attr_list", "codehilite", "md_in_html"],
        extension_configs={
            "toc": {"permalink": "#", "toc_depth": "2-3"},
            "codehilite": {"guess_lang": False, "css_class": "hl"},
        },
    )


def page_url(slug: str) -> str:
    return "docs/" if slug == "index" else f"docs/{slug}/"


def strip_tags(html: str) -> str:
    return re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", html)).strip()


def pygments_css() -> str:
    light = HtmlFormatter(style="default").get_style_defs(".hl")
    dark = HtmlFormatter(style="github-dark").get_style_defs('[data-theme="dark"] .hl')
    return light + "\n" + dark + "\n"


def build() -> None:
    if OUT.exists():
        shutil.rmtree(OUT)
    OUT.mkdir(parents=True)

    env = Environment(
        loader=FileSystemLoader(DOCS / "templates"),
        autoescape=select_autoescape(["html"]),
        trim_blocks=True,
        lstrip_blocks=True,
    )

    # ---- load pages ------------------------------------------------------
    pages: dict[str, dict] = {}
    for md_file in sorted((DOCS / "content").glob("*.md")):
        meta, body = parse_front_matter(md_file.read_text(encoding="utf-8"))
        md = make_md()
        html = md.convert(body)
        pages[md_file.stem] = {
            "slug": md_file.stem,
            "title": meta.get("title", md_file.stem),
            "description": meta.get("description", ""),
            "html": html,
            "toc": [t for t in md.toc_tokens[0]["children"]] if md.toc_tokens and md.toc_tokens[0].get("children") else [],
            "source": f"docs/content/{md_file.name}",
        }

    ordered = [s for _, slugs in NAV for s in slugs]
    missing = [s for s in ordered if s not in pages]
    unlisted = [s for s in pages if s not in ordered]
    if missing or unlisted:
        sys.exit(f"nav mismatch: missing={missing} unlisted={unlisted}")

    nav = [
        {"title": title, "items": [{"slug": s, "title": pages[s]["title"], "url": page_url(s)} for s in slugs]}
        for title, slugs in NAV
    ]

    # ---- render docs pages -------------------------------------------------
    tpl = env.get_template("page.html")
    search_index = []
    for i, slug in enumerate(ordered):
        p = pages[slug]
        url = page_url(slug)
        depth = url.count("/")
        root = "../" * depth if depth else "./"
        prev_p = pages[ordered[i - 1]] if i > 0 else None
        next_p = pages[ordered[i + 1]] if i < len(ordered) - 1 else None
        out_dir = OUT / url
        out_dir.mkdir(parents=True, exist_ok=True)
        (out_dir / "index.html").write_text(
            tpl.render(
                page=p, nav=nav, root=root, current=slug, repo=REPO,
                prev=prev_p and {"title": prev_p["title"], "url": root + page_url(prev_p["slug"])},
                next=next_p and {"title": next_p["title"], "url": root + page_url(next_p["slug"])},
                edit_url=f"{REPO}/edit/main/{p['source']}",
            ),
            encoding="utf-8",
        )
        search_index.append({"title": p["title"], "url": url, "text": strip_tags(p["html"])[:4000]})
        for h in p["toc"]:
            search_index.append({"title": f"{p['title']} › {h['name']}", "url": f"{url}#{h['id']}", "text": ""})

    # ---- landing page ------------------------------------------------------
    (OUT / "index.html").write_text(
        env.get_template("home.html").render(root="./", repo=REPO, nav=nav), encoding="utf-8"
    )

    # ---- 404 ---------------------------------------------------------------
    (OUT / "404.html").write_text(
        env.get_template("404.html").render(root="/yaml-gen/", repo=REPO), encoding="utf-8"
    )

    # ---- assets, reference, search ------------------------------------------
    shutil.copytree(DOCS / "assets", OUT / "assets")
    (OUT / "assets" / "pygments.css").write_text(pygments_css(), encoding="utf-8")
    (OUT / "assets" / "search-index.json").write_text(json.dumps(search_index), encoding="utf-8")

    ref_src = ROOT / "web" / "docs.html"
    if ref_src.exists():
        ref = ref_src.read_text(encoding="utf-8")
        ref = ref.replace('<a href="/">&larr; Back to GUI</a>', '<a href="../docs/">&larr; Back to documentation</a>')
        ref = ref.replace("<title>yaml-gen Documentation</title>", "<title>Configuration reference — yaml-gen</title>")
        (OUT / "reference").mkdir()
        (OUT / "reference" / "index.html").write_text(ref, encoding="utf-8")

    (OUT / ".nojekyll").write_text("", encoding="utf-8")
    print(f"built {len(ordered)} pages + landing + reference -> {OUT}")


def serve() -> None:
    handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=str(OUT))
    with socketserver.TCPServer(("", 8000), handler) as httpd:
        print("serving http://localhost:8000")
        httpd.serve_forever()


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--serve", action="store_true")
    args = ap.parse_args()
    build()
    if args.serve:
        serve()
