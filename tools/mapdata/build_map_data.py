#!/usr/bin/env python3
"""Builds internal/web/static/app/map-data.js, the offline base map of the
location picker (F-32).

The picker must work on the station's own hotspot, where the visitor has no
internet, and must not send the station's location to a tile server. So the
map ships with the app: coarse country outlines for the world, states,
rivers and lakes for orientation, and a searchable town list. The BirdNET
range model needs the place only to 10-25 km, which this level of detail
easily allows.

Sources (download into one directory, then run this script on it):
  Natural Earth, public domain - https://www.naturalearthdata.com
  (github.com/nvkelso/natural-earth-vector, folder geojson/):
    ne_50m_admin_0_countries.geojson
    ne_10m_admin_1_states_provinces_lines.geojson
    ne_10m_rivers_lake_centerlines.geojson
    ne_50m_lakes.geojson
    ne_10m_populated_places.geojson
  GeoNames, CC BY 4.0 - https://download.geonames.org/export/dump/
    cities15000.zip
    alternatenames/DE.zip, AT.zip, CH.zip (saved as alternatenames_DE.zip, ...)

Usage:
  python tools/mapdata/build_map_data.py <source-dir> internal/web/static/app/map-data.js

Standard library only. Coordinates are stored as hundredths of a degree
(~1 km), delta-encoded per line with the polyline algorithm.
"""

import json
import math
import sys
import zipfile
from pathlib import Path

DACH = ("DE", "AT", "CH")
DACH_A3 = ("DEU", "AUT", "CHE")
EUROPE = (-25.0, 34.0, 45.0, 72.0)  # lon/lat box for rivers, lakes, towns
MAX_LAT = 84.0  # Web Mercator stops near the poles; Antarctica is dropped

# Douglas-Peucker tolerances in degrees. The map is read at ~1-5 km per
# pixel; finer detail would only grow the file.
TOL_COUNTRY = 0.03
TOL_COUNTRY_FAR = 0.08  # outside Europe
TOL_STATE = 0.02
TOL_RIVER = 0.02
TOL_LAKE = 0.02


def load(src, name):
    with open(src / name, encoding="utf-8") as fh:
        return json.load(fh)["features"]


def in_box(lon, lat, box=EUROPE):
    return box[0] <= lon <= box[2] and box[1] <= lat <= box[3]


def simplify(points, tol):
    """Douglas-Peucker, iterative; keeps first and last point."""
    if len(points) < 3:
        return points
    keep = [False] * len(points)
    keep[0] = keep[-1] = True
    stack = [(0, len(points) - 1)]
    while stack:
        a, b = stack.pop()
        ax, ay = points[a]
        bx, by = points[b]
        dx, dy = bx - ax, by - ay
        norm = math.hypot(dx, dy)
        best, best_i = -1.0, -1
        for i in range(a + 1, b):
            px, py = points[i]
            if norm == 0:
                d = math.hypot(px - ax, py - ay)
            else:
                d = abs(dy * px - dx * py + bx * ay - by * ax) / norm
            if d > best:
                best, best_i = d, i
        if best > tol:
            keep[best_i] = True
            stack.extend(((a, best_i), (best_i, b)))
    return [p for p, k in zip(points, keep) if k]


def quantize(points):
    """Hundredths of a degree, consecutive duplicates removed."""
    out = []
    for lon, lat in points:
        q = (round(lon * 100), round(max(-MAX_LAT, min(MAX_LAT, lat)) * 100))
        if not out or out[-1] != q:
            out.append(q)
    return out


def encode(points):
    """Polyline encoding of (lon, lat) hundredths, deltas from the previous point."""
    chars = []
    prev = (0, 0)
    for pt in points:
        for value in (pt[0] - prev[0], pt[1] - prev[1]):
            value = ~(value << 1) if value < 0 else value << 1
            while value >= 0x20:
                chars.append(chr((0x20 | (value & 0x1F)) + 63))
                value >>= 5
            chars.append(chr(value + 63))
        prev = pt
    return "".join(chars)


def line(points, tol, min_points=2):
    pts = quantize(simplify(points, tol))
    return encode(pts) if len(pts) >= min_points else None


def lines_of(geometry):
    if geometry is None:
        return []
    if geometry["type"] == "LineString":
        return [geometry["coordinates"]]
    if geometry["type"] == "MultiLineString":
        return geometry["coordinates"]
    return []


def rings_of(geometry):
    if geometry is None:
        return []
    if geometry["type"] == "Polygon":
        return geometry["coordinates"]
    if geometry["type"] == "MultiPolygon":
        return [ring for poly in geometry["coordinates"] for ring in poly]
    return []


def countries(src):
    out = []
    for feature in load(src, "ne_50m_admin_0_countries.geojson"):
        if feature["properties"].get("ADM0_A3") == "ATA":
            continue
        rings = []
        for ring in rings_of(feature["geometry"]):
            near = any(in_box(lon, lat) for lon, lat in ring)
            enc = line(ring, TOL_COUNTRY if near else TOL_COUNTRY_FAR, min_points=4)
            if enc:
                rings.append(enc)
        if rings:
            out.append(rings)
    return out


def states(src):
    out = []
    for feature in load(src, "ne_10m_admin_1_states_provinces_lines.geojson"):
        if feature["properties"].get("ADM0_A3") not in DACH_A3:
            continue
        for pts in lines_of(feature["geometry"]):
            enc = line(pts, TOL_STATE)
            if enc:
                out.append(enc)
    return out


def rivers(src):
    out = []
    for feature in load(src, "ne_10m_rivers_lake_centerlines.geojson"):
        for pts in lines_of(feature["geometry"]):
            if any(in_box(lon, lat) for lon, lat in pts):
                enc = line(pts, TOL_RIVER)
                if enc:
                    out.append(enc)
    return out


def lakes(src):
    out = []
    for feature in load(src, "ne_50m_lakes.geojson"):
        rings = [ring for ring in rings_of(feature["geometry"]) if any(in_box(lon, lat) for lon, lat in ring)]
        enc = [e for e in (line(r, TOL_LAKE, min_points=4) for r in rings) if e]
        if enc:
            out.append(enc)
    return out


def tier(population, capital):
    """Label priority: 0 shows first when zoomed out."""
    if capital or population >= 1_000_000:
        return 0
    if population >= 300_000:
        return 1
    if population >= 100_000:
        return 2
    if population >= 40_000:
        return 3
    return 4


def geonames_names(src, country):
    """Preferred German and English names per geonameid of one country."""
    names = {}
    with zipfile.ZipFile(src / f"alternatenames_{country}.zip") as zf:
        for row in zf.read(f"{country}.txt").decode("utf-8").splitlines():
            cols = row.split("\t")
            if len(cols) < 8 or cols[2] not in ("de", "en"):
                continue
            if cols[6] == "1" or cols[7] == "1":  # colloquial or historic
                continue
            preferred = cols[4] == "1"
            entry = names.setdefault(cols[1], {})
            if preferred or cols[2] not in entry:
                entry[cols[2]] = cols[3]
    return names


def towns(src):
    """DACH towns from 15,000 inhabitants (GeoNames), larger towns elsewhere
    in Europe and capitals and metropolises worldwide (Natural Earth)."""
    out = []
    alt = {}
    for country in DACH:
        alt.update(geonames_names(src, country))
    with zipfile.ZipFile(src / "cities15000.zip") as zf:
        for row in zf.read("cities15000.txt").decode("utf-8").splitlines():
            cols = row.split("\t")
            if cols[8] not in DACH or cols[7] in ("PPLX", "PPLH", "PPLQ", "PPLW"):
                continue
            names = alt.get(cols[0], {})
            de = names.get("de", cols[1])
            en = names.get("en", cols[1])
            out.append((float(cols[5]), float(cols[4]), tier(int(cols[14] or 0), cols[7] == "PPLC"), de, en))
    for feature in load(src, "ne_10m_populated_places.geojson"):
        p = feature["properties"]
        if p["ADM0_A3"] in DACH_A3:
            continue
        lon, lat, pop = p["LONGITUDE"], p["LATITUDE"], p["POP_MAX"] or 0
        capital = p["FEATURECLA"] == "Admin-0 capital"
        if not (capital or pop >= 2_000_000 or (in_box(lon, lat) and pop >= 150_000)):
            continue
        en = p.get("NAME_EN") or p["NAME"]
        de = p.get("NAME_DE") or en
        out.append((lon, lat, tier(pop, capital), de, en))
    out.sort(key=lambda c: (c[2], c[3]))
    cities = []
    for lon, lat, rank, de, en in out:
        entry = [round(lon * 100), round(lat * 100), rank, de]
        if en != de:
            entry.append(en)
        cities.append(entry)
    return cities


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src, dst = Path(sys.argv[1]), Path(sys.argv[2])
    data = {
        "countries": countries(src),
        "states": states(src),
        "rivers": rivers(src),
        "lakes": lakes(src),
        "cities": towns(src),
    }
    body = json.dumps(data, ensure_ascii=False, separators=(",", ":"))
    dst.write_text(
        "// map-data.js — offline base map of the location picker (F-32).\n"
        "// Generated by tools/mapdata/build_map_data.py; do not edit by hand.\n"
        "// Natural Earth (public domain), GeoNames (CC BY 4.0, geonames.org).\n"
        "// Lines: polyline-encoded hundredths of a degree (lon, lat deltas).\n"
        "// Cities: [lon*100, lat*100, tier, German name, English name if different].\n"
        f"export default {body};\n",
        encoding="utf-8",
        newline="\n",
    )
    counts = ", ".join(f"{k} {len(v)}" for k, v in data.items())
    print(f"wrote {dst} ({dst.stat().st_size / 1024:.0f} KB): {counts}")


if __name__ == "__main__":
    main()
