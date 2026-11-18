#!/usr/bin/env python3
"""
Sync Colleges Registry (tru-main.colleges_registry)
Ingests and deduplicates:
  1. tru-main.qs_rankings (~3,008 records)
  2. tru-main.qs_university_directory (~7,430 records)
  3. /home/ramji/Music/university.xlsx ('Fees Data' sheet, ~3,398 rows)

Maintains:
  - Unique index on college_slug
  - Retention of authentic QS country
  - Multi-source tracking (sources: ["qs", "excel"])
  - Target year (current_year + 1)
  - Idempotent execution
"""

import os
import sys
import re
import unicodedata
from datetime import datetime, timezone
import pymongo
from pymongo import UpdateOne, IndexModel, ASCENDING

EXCEL_PATH = "/home/ramji/Music/university.xlsx"
MONGO_URI = os.getenv("MONGO_URI", "mongodb://localhost:27017/")
DB_NAME = "tru-main"

CURRENT_YEAR = datetime.now(timezone.utc).year
TARGET_YEAR = CURRENT_YEAR + 1  # 2027

US_STATES = {
    "alabama", "alaska", "arizona", "arkansas", "california", "colorado", "connecticut", "delaware",
    "florida", "georgia", "hawaii", "idaho", "illinois", "indiana", "iowa", "kansas", "kentucky",
    "louisiana", "maine", "maryland", "massachusetts", "michigan", "minnesota", "mississippi", "missouri",
    "montana", "nebraska", "nevada", "new hampshire", "new jersey", "new mexico", "new york",
    "north carolina", "north dakota", "ohio", "oklahoma", "oregon", "pennsylvania", "rhode island",
    "south carolina", "south dakota", "tennessee", "texas", "utah", "vermont", "virginia",
    "washington", "west virginia", "wisconsin", "wyoming"
}

INDIA_KEYWORDS = [
    "iit", "nit", "iiit", "iim", "bits", "vellore", "anna university", "tamil nadu", "delhi", "mumbai",
    "bengaluru", "bangalore", "pune", "kolkata", "hyderabad", "ahmedabad", "kerala", "karnataka", "punjab",
    "rajasthan", "gujarat", "maharashtra", "uttar pradesh", "odisha", "assam", "telangana", "andhra", "india",
    "patil", "amity", "thapar", "manipal", "srm", "symbiosis", "kiit"
]

UK_KEYWORDS = ["united kingdom", "london", "oxford", "cambridge", "edinburgh", "manchester", "bristol", "glasgow", "birmingham", "leeds", "sheffield", "nottingham", "southampton", "warwick"]
CANADA_KEYWORDS = ["canada", "toronto", "mcgill", "british columbia", "waterloo", "montreal", "alberta", "calgary", "ottawa"]
AUSTRALIA_KEYWORDS = ["australia", "melbourne", "sydney", "queensland", "monash", "unsw", "adelaide"]

def slugify(text: str) -> str:
    """Canonical slug generator matching Go Engine detailPipelineKey."""
    if not text:
        return ""
    text = unicodedata.normalize("NFKD", str(text))
    text = "".join(c for c in text if not unicodedata.combining(c))
    text = text.lower()
    text = re.sub(r"[^a-z0-9]+", "_", text)
    return text.strip("_")

def secondary_slug(text: str) -> str:
    """Secondary normalized slug for fuzzy alias matching."""
    if not text:
        return ""
    text = unicodedata.normalize("NFKD", str(text))
    text = "".join(c for c in text if not unicodedata.combining(c))
    text = text.lower()
    # Normalize language variants
    text = re.sub(r"\b(universite|universidad|universita|universitat)\b", "university", text)
    # Strip after comma if city/country is appended
    text = re.sub(r",.*$", "", text)
    text = re.sub(r"[^a-z0-9]+", "_", text)
    return text.strip("_")

def infer_country(name: str, qs_countries: list) -> str:
    """Infer country for net-new Excel institutions when QS record does not exist."""
    low = name.lower()
    # 1. Exact match with known QS country in institution name
    for c in qs_countries:
        if len(c) > 3 and re.search(r"\b" + re.escape(c.lower()) + r"\b", low):
            return c

    # 2. Key academic hubs and national keyword matching
    for kw in INDIA_KEYWORDS:
        if re.search(r"\b" + re.escape(kw) + r"\b", low):
            return "India"
    for state in US_STATES:
        if re.search(r"\b" + re.escape(state) + r"\b", low):
            return "United States"
    for kw in UK_KEYWORDS:
        if re.search(r"\b" + re.escape(kw) + r"\b", low):
            return "United Kingdom"
    for kw in CANADA_KEYWORDS:
        if re.search(r"\b" + re.escape(kw) + r"\b", low):
            return "Canada"
    for kw in AUSTRALIA_KEYWORDS:
        if re.search(r"\b" + re.escape(kw) + r"\b", low):
            return "Australia"

    return "Global"

def main():
    print(f"=== Starting Colleges Registry Sync (Target Year: {TARGET_YEAR}) ===")
    client = pymongo.MongoClient(MONGO_URI)
    db = client[DB_NAME]
    reg_col = db["colleges_registry"]

    # 1. Ensure indexes
    print("[1/5] Ensuring MongoDB indexes on colleges_registry...")
    reg_col.create_indexes([
        IndexModel([("college_slug", ASCENDING)], unique=True, name="colleges_registry_slug_unique"),
        IndexModel([("name", ASCENDING)], name="colleges_registry_name"),
        IndexModel([("country", ASCENDING)], name="colleges_registry_country"),
        IndexModel([("target_year", ASCENDING)], name="colleges_registry_target_year"),
        IndexModel([("sources", ASCENDING)], name="colleges_registry_sources"),
    ])
    print("      Indexes verified.")

    # Distinct countries from QS directory for inference
    qs_countries = sorted([c for c in db.qs_university_directory.distinct("country") if c and len(c) > 3], key=len, reverse=True)

    # 2. Ingest QS Rankings
    print("[2/5] Ingesting QS Rankings (qs_rankings)...")
    qs_rankings_cursor = db.qs_rankings.find({})
    rank_ops = []
    now = datetime.now(timezone.utc)

    for doc in qs_rankings_cursor:
        raw_name = doc.get("name", "").strip()
        if not raw_name:
            continue
        slug = slugify(raw_name)
        if not slug:
            continue

        country = doc.get("country", "").strip() or "Global"
        rank = doc.get("rank", "")
        website = doc.get("inner_url", "") or doc.get("key", "")

        update_doc = {
            "$set": {
                "college_slug": slug,
                "name": raw_name,
                "country": country,
                "target_year": TARGET_YEAR,
                "rank": rank,
                "is_qs_ranked": True,
                "updated_at": now,
            },
            "$setOnInsert": {
                "created_at": now,
                "last_scrape_status": "not_scraped",
            },
            "$addToSet": {
                "sources": "qs",
            }
        }
        if website:
            update_doc["$set"]["website"] = website

        rank_ops.append(UpdateOne({"college_slug": slug}, update_doc, upsert=True))

    if rank_ops:
        res = reg_col.bulk_write(rank_ops, ordered=False)
        print(f"      QS Rankings processed: upserted={len(res.upserted_ids)}, modified={res.modified_count}")

    # 3. Ingest QS University Directory
    print("[3/5] Ingesting QS University Directory (qs_university_directory)...")
    qs_dir_cursor = db.qs_university_directory.find({})
    dir_ops = []

    for doc in qs_dir_cursor:
        raw_name = doc.get("name", "").strip()
        if not raw_name:
            continue
        slug = slugify(raw_name)
        if not slug:
            continue

        country = doc.get("country", "").strip() or "Global"
        is_ranked = doc.get("is_qs_ranked", False)
        website = doc.get("inner_url", "") or doc.get("key", "")

        update_doc = {
            "$set": {
                "college_slug": slug,
                "target_year": TARGET_YEAR,
                "updated_at": now,
            },
            "$setOnInsert": {
                "name": raw_name,
                "country": country,
                "is_qs_ranked": is_ranked,
                "created_at": now,
                "last_scrape_status": "not_scraped",
            },
            "$addToSet": {
                "sources": "qs",
                "aliases": raw_name,
            }
        }
        if website:
            update_doc["$setOnInsert"]["website"] = website

        dir_ops.append(UpdateOne({"college_slug": slug}, update_doc, upsert=True))

    if dir_ops:
        res = reg_col.bulk_write(dir_ops, ordered=False)
        print(f"      QS Directory processed: upserted={len(res.upserted_ids)}, modified={res.modified_count}")

    # Build existing slug and secondary slug index for Excel merging
    print("[4/5] Reading existing registry cache for high-fidelity Excel matching...")
    existing_registry = list(reg_col.find({}, {"_id": 1, "college_slug": 1, "name": 1, "country": 1, "sources": 1}))
    slug_to_item = {item["college_slug"]: item for item in existing_registry}
    sec_to_slug = {}
    for item in existing_registry:
        sec = secondary_slug(item.get("name", ""))
        if sec and sec not in sec_to_slug:
            sec_to_slug[sec] = item["college_slug"]

    # 4. Ingest and Deduplicate Excel File
    print(f"[5/5] Ingesting universities from {EXCEL_PATH}...")
    import openpyxl
    wb = openpyxl.load_workbook(EXCEL_PATH, read_only=True)
    ws = wb["Fees Data"]

    excel_matched_count = 0
    excel_new_count = 0
    excel_ops = []

    for row in list(ws.iter_rows(values_only=True))[1:]:
        university_id = row[0]
        raw_name = str(row[1]).strip() if row[1] else ""
        if not raw_name or raw_name == "None":
            continue

        primary_slug = slugify(raw_name)
        sec_slug = secondary_slug(raw_name)
        if not primary_slug:
            continue

        # Check match against existing registry
        target_slug = None
        if primary_slug in slug_to_item:
            target_slug = primary_slug
        elif sec_slug in sec_to_slug:
            target_slug = sec_to_slug[sec_slug]

        if target_slug:
            # Match found: Retain authentic QS country, append 'excel' to sources, store external ID
            excel_matched_count += 1
            op = UpdateOne(
                {"college_slug": target_slug},
                {
                    "$addToSet": {
                        "sources": "excel",
                        "aliases": raw_name,
                    },
                    "$set": {
                        f"external_ids.excel_university_id": university_id,
                        "updated_at": now,
                    }
                }
            )
            excel_ops.append(op)
        else:
            # Net-new institution: Infer country or default to 'Global'
            excel_new_count += 1
            inferred = infer_country(raw_name, qs_countries)
            new_item = {
                "college_slug": primary_slug,
                "name": raw_name,
                "country": inferred,
                "external_ids": {"excel_university_id": university_id},
                "aliases": [raw_name],
                "target_year": TARGET_YEAR,
                "is_qs_ranked": False,
                "last_scrape_status": "not_scraped",
                "created_at": now,
            }
            op = UpdateOne(
                {"college_slug": primary_slug},
                {
                    "$setOnInsert": new_item,
                    "$set": {"updated_at": now},
                    "$addToSet": {"sources": "excel"}
                },
                upsert=True
            )
            excel_ops.append(op)
            # Add to local cache to prevent duplicates within Excel itself
            slug_to_item[primary_slug] = new_item
            if sec_slug:
                sec_to_slug[sec_slug] = primary_slug

    if excel_ops:
        res = reg_col.bulk_write(excel_ops, ordered=False)
        print(f"      Excel merge complete: matched={excel_matched_count}, net_new_inserted={excel_new_count}")

    # Final Verification Metrics
    total_colleges = reg_col.count_documents({})
    qs_only = reg_col.count_documents({"sources": ["qs"]})
    excel_only = reg_col.count_documents({"sources": ["excel"]})
    both_sources = reg_col.count_documents({"sources": {"$all": ["qs", "excel"]}})
    qs_total = reg_col.count_documents({"sources": "qs"})
    excel_total = reg_col.count_documents({"sources": "excel"})

    print("\n=== Colleges Registry Final Verification ===")
    print(f"Total Unique Colleges in Registry : {total_colleges}")
    print(f"QS Verified Total                 : {qs_total}")
    print(f"Excel Total Ingested              : {excel_total}")
    print(f"Overlapping Institutions (Both)   : {both_sources}")
    print(f"QS Exclusive Institutions         : {qs_only}")
    print(f"Excel Exclusive Institutions      : {excel_only}")
    print("============================================\n")

if __name__ == "__main__":
    main()
