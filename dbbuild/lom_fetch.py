"""Fetch the Live Object Model reference pages from docs.cycling74.com (standard library only).

Max does not install the LOM reference, so the database build downloads the 46 pages under /apiref/lom/.
Pages are kept as JSON in a cache folder, so a rebuild fetches only what is missing.
"""
import sys
import time
import urllib.request
from pathlib import Path

from scrape_docs import PageCache, extract_page_data, parse_sitemap, SITEMAP_URL

LOM_PREFIX = "https://docs.cycling74.com/apiref/lom"
DELAY_SECONDS = 0.75
TIMEOUT_SECONDS = 30
USER_AGENT = "max9cli-dbbuild"


def _get(url: str) -> str:
    req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(req, timeout=TIMEOUT_SECONDS) as resp:
        return resp.read().decode("utf-8")


def fetch_lom(cache_dir: Path) -> tuple[int, int]:
    """Download every LOM page not yet in cache_dir. Returns (fetched, failed). Raises OSError when the sitemap cannot be read."""
    urls = [u for u in parse_sitemap(_get(SITEMAP_URL))["apiref"] if u.startswith(LOM_PREFIX)]
    cache = PageCache(cache_dir)
    fetched = failed = 0
    for url in urls:
        if cache.is_cached(url):
            continue
        try:
            cache.store(url, extract_page_data(_get(url)))
            fetched += 1
        except Exception as e:
            print(f"  [lom] {url}: {e}", file=sys.stderr)
            failed += 1
        time.sleep(DELAY_SECONDS)
    return fetched, failed
