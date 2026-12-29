"""Read-only GHN v3 catalogue audit. Never creates an order or changes a DB.

Credentials are read only from SHIPPING_GHN_TOKEN / SHIPPING_GHN_SHOP_ID.
Names matching only a GHN alias remain REVIEW_REQUIRED, not a proof that
preview/create accepts the national name. No fuzzy or cross-province matching.
"""
import argparse
import json
import os
from pathlib import Path
import sys
import unicodedata
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import HTTPRedirectHandler, Request, build_opener

ROOT = Path(__file__).resolve().parents[1]
BASES = {"https://dev-online-gateway.ghn.vn", "https://online-gateway.ghn.vn"}


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def normalized(name):
    return unicodedata.normalize("NFC", name).strip().casefold()


def compare_name(unit, candidates):
    name = normalized(unit["name"])
    matches = [c for c in candidates if c.get("status") == 1 and
               name in [normalized(c["name"])] +
               [normalized(a) for a in c.get("extension_names", [])]]
    if len(matches) != 1:
        return {"code": unit["code"], "name": unit["name"],
                "result": "MISSING" if not matches else "AMBIGUOUS"}
    candidate = matches[0]
    return {"code": unit["code"], "name": unit["name"],
            "ghn_id": candidate["_id"], "ghn_name": candidate["name"],
            "result": "EXACT" if unit["name"] == candidate["name"] else "REVIEW_REQUIRED"}


def catalogue(base, path, token, shop, **query):
    opener = build_opener(NoRedirect())
    rows = []
    for offset in range(0, 10000, 200):
        request = Request(base + path + "?" + urlencode(dict(query, offset=offset, limit=200)),
                          headers={"Token": token, "ShopId": shop, "Accept": "application/json"})
        with opener.open(request, timeout=15) as response:
            raw = response.read(2 * 1024 * 1024 + 1)
        if len(raw) > 2 * 1024 * 1024:
            raise ValueError("GHN catalogue response exceeds limit")
        payload = json.loads(raw)
        if not isinstance(payload, dict) or payload.get("code") != 200 or not isinstance(payload.get("data"), list):
            raise ValueError("GHN catalogue returned invalid/unknown province data")
        page = payload["data"]
        for item in page:
            if (not isinstance(item, dict) or type(item.get("_id")) is not int or item["_id"] <= 0
                    or not isinstance(item.get("name"), str)
                    or not isinstance(item.get("extension_names", []), list)
                    or any(not isinstance(a, str) for a in item.get("extension_names", []))
                    or ("province_id" in query and item.get("parent_id") != query["province_id"])):
                raise ValueError("GHN catalogue contains invalid identity or parent")
            if any(previous["_id"] == item["_id"] for previous in rows):
                raise ValueError("GHN catalogue repeated an ID/page")
            rows.append(item)
        if len(page) < 200:
            return rows
    raise ValueError("GHN catalogue pagination exceeds limit")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--province-code", action="append", help="National province code; repeat to limit scope")
    parser.add_argument("--dataset", type=Path, default=ROOT / "services/order-service/internal/administrative/administrative_units.json")
    args = parser.parse_args()
    token = os.environ.get("SHIPPING_GHN_TOKEN", "").strip()
    shop = os.environ.get("SHIPPING_GHN_SHOP_ID", "").strip()
    base = os.environ.get("SHIPPING_GHN_BASE_URL", "https://dev-online-gateway.ghn.vn").rstrip("/")
    if not token or not shop.isdigit() or int(shop) <= 0 or base not in BASES:
        parser.error("Valid GHN token/shop and an official HTTPS GHN origin are required")
    try:
        units = json.loads(args.dataset.read_text(encoding="utf-8"))["units"]
        provinces = [u for u in units if u["level"] == "PROVINCE"]
        if args.province_code:
            requested = set(args.province_code)
            provinces = [p for p in provinces if p["code"] in requested]
            if {p["code"] for p in provinces} != requested:
                raise ValueError("Unknown national province code")
        if not provinces:
            raise ValueError("No provinces selected")
        remote = catalogue(base, "/shiip/public-api/v3/master-data/province/all", token, shop)
        results = []
        for province in provinces:
            match = compare_name(province, remote)
            match["level"] = "PROVINCE"
            results.append(match)
            if "ghn_id" not in match:
                continue
            wards = catalogue(base, "/shiip/public-api/v3/master-data/ward/all-by-province-id",
                              token, shop, province_id=match["ghn_id"])
            for ward in (u for u in units if u["level"] == "WARD" and u["parent_code"] == province["code"]):
                result = compare_name(ward, wards)
                result.update(level="WARD", province_code=province["code"])
                results.append(result)
        print(json.dumps({"origin": base, "checked": len(results), "results": results,
                          "preview_create_verified": False}, ensure_ascii=False, indent=2))
        return 0 if all(r["result"] == "EXACT" for r in results) else 1
    except HTTPError as error:
        print(f"GHN catalogue HTTP {error.code}; credentials and response body are not logged", file=sys.stderr)
    except (URLError, TimeoutError, OSError, ValueError, KeyError, TypeError):
        print("Catalogue audit failed; no order or database was changed", file=sys.stderr)
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
