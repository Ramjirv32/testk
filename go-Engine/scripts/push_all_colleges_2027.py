#!/usr/bin/env python3
import os
import json
import time
from datetime import datetime, timezone
import pymongo
from pymongo import UpdateOne

def clean_folder_name(folder_name):
    return " ".join(word.capitalize() for word in folder_name.replace("_", " ").split())

def main():
    base_dir = "/home/ramji/Desktop/checking/brosweros-agent/ui-backend/allcollges/2027"
    mongo_uri = "mongodb://localhost:27017/"
    
    print(f"Connecting to MongoDB at {mongo_uri}...")
    client = pymongo.MongoClient(mongo_uri)
    db = client["tru-main"]
    coll = db["college_details"]
    
    # Verify index
    coll.create_index([("college_name", 1)], collation={"locale": "en", "strength": 2})
    
    print("Collecting all college folders...")
    college_folders = []
    for root, dirs, files in os.walk(base_dir):
        if "overview.json" in files:
            college_folders.append(root)
            
    total_colleges = len(college_folders)
    print(f"Found {total_colleges} colleges to ingest.")
    
    batch_size = 200
    ops = []
    inserted_count = 0
    start_time = time.time()
    
    for idx, folder in enumerate(college_folders, 1):
        try:
            files_data = {}
            for fname in os.listdir(folder):
                if fname.endswith(".json"):
                    fpath = os.path.join(folder, fname)
                    with open(fpath, "r", encoding="utf-8") as fp:
                        files_data[fname] = json.load(fp)
                        
            ov = files_data.get("overview.json", {})
            rk_raw = files_data.get("rankings.json", files_data.get("ranking.json", {}))
            rk = rk_raw.get("rankings", rk_raw) if isinstance(rk_raw, dict) else {}
            
            pl_raw = files_data.get("placements.json", files_data.get("placements_statistics.json", {}))
            pl = pl_raw.get("placements", pl_raw) if isinstance(pl_raw, dict) else {}
            
            fe_raw = files_data.get("fees.json", {})
            fe = fe_raw.get("fees", fe_raw) if isinstance(fe_raw, dict) else {}
            
            camp_raw = files_data.get("campus.json", files_data.get("infrastructure_accommodations.json", {}))
            camp = camp_raw.get("campus", camp_raw) if isinstance(camp_raw, dict) else {}
            
            st = files_data.get("student_statistics.json", {})
            st_dem = st.get("data", {}).get("student_demographics", {})
            
            depts_raw = files_data.get("departments.json", {})
            depts = depts_raw.get("departments", []) if isinstance(depts_raw, dict) else []
            
            sch_raw = files_data.get("scholarships.json", {})
            sch = sch_raw.get("scholarships", sch_raw.get("data", [])) if isinstance(sch_raw, dict) else []
            
            ug_courses = files_data.get("ug.json", {}).get("courses", [])
            pg_courses = files_data.get("pg.json", {}).get("courses", [])
            phd_courses = files_data.get("phd.json", {}).get("courses", [])
            
            ug_progs = [c.get("course_name") or c.get("title") for c in ug_courses if isinstance(c, dict) and (c.get("course_name") or c.get("title"))]
            pg_progs = [c.get("course_name") or c.get("title") for c in pg_courses if isinstance(c, dict) and (c.get("course_name") or c.get("title"))]
            phd_progs = [c.get("course_name") or c.get("title") for c in phd_courses if isinstance(c, dict) and (c.get("course_name") or c.get("title"))]
            dept_names = [d.get("name") for d in depts if isinstance(d, dict) and d.get("name")]
            
            # Resolve name
            college_name = (
                st.get("canonical_name") or
                files_data.get("ug.json", {}).get("institution_name") or
                files_data.get("departments.json", {}).get("institution_name") or
                ov.get("institution_name") or
                ov.get("college_name") or
                clean_folder_name(os.path.basename(folder))
            ).strip()
            
            # Resolve country
            country = st.get("country")
            if not country:
                rel = os.path.relpath(folder, base_dir)
                parts = rel.split(os.sep)
                if len(parts) > 1:
                    country = parts[0].replace("_", " ")
            if not country:
                loc = ov.get("location", "")
                if "," in loc:
                    country = loc.split(",")[-1].strip()
            if not country:
                country = "Global"

            country_overrides = {
                'Bosnia_and_Herzegovina': 'Bosnia and Herzegovina',
                'Burkina_Faso': 'Burkina Faso',
                'Cayman_Islands': 'Cayman Islands',
                'Central_African_Republic': 'Central African Republic',
                'Congo_-_Brazzaville': 'Republic of the Congo',
                'Costa_Rica': 'Costa Rica',
                'Cote_d_Ivoire': "Côte d'Ivoire",
                'Czech_Republic': 'Czech Republic',
                'Czechia': 'Czech Republic',
                'Dominican_Republic': 'Dominican Republic',
                'El_Salvador': 'El Salvador',
                'French_Polynesia': 'French Polynesia',
                'Hong_Kong': 'Hong Kong',
                'Myanmar_(Burma)': 'Myanmar',
                'New_Zealand': 'New Zealand',
                'North_Macedonia': 'North Macedonia',
                'Northern_Cyprus': 'Northern Cyprus',
                'Palestinian_Territories': 'Palestine',
                'Puerto_Rico': 'Puerto Rico',
                'Saudi_Arabia': 'Saudi Arabia',
                'South_Africa': 'South Africa',
                'South_Korea': 'South Korea',
                'Sri_Lanka': 'Sri Lanka',
                'Trinidad_and_Tobago': 'Trinidad and Tobago',
                'United_Arab_Emirates': 'United Arab Emirates',
                'United_Kingdom': 'United Kingdom',
                'United_States': 'United States',
                'USA': 'United States',
                'Türkiye': 'Turkey',
                'TR': 'Turkey',
                'Çanakkale_Campus': 'Turkey',
                'Istanbul_Sabahattin_Zaim_University_Halkali_Central_Campus': 'Turkey',
                'IZMIR EKONOMI UNIVERSITESI ': 'Turkey',
                'Kerem_Aydınlar': 'Turkey',
                'Main_Campus': 'Turkey',
                'AN': 'Curaçao',
                'Spain / France / United Kingdom': 'Spain',
            }
            if country in country_overrides:
                country = country_overrides[country]
            else:
                country = country.replace("_", " ").strip()
                
            # Normalize rankings dictionary so both old and new keys exist
            qs_rank = rk.get("qs_world_rank") or rk.get("qs_world")
            the_rank = rk.get("the_world_rank") or rk.get("the_world")
            qs_asia = rk.get("qs_asia_rank") or rk.get("qs_asia")
            nirf_band = rk.get("nirf_rank_or_band") or rk.get("nirf_rank") or rk.get("nirf_2025")
            
            rk_normalized = {
                **rk,
                "qs_world": qs_rank,
                "qs_world_rank": qs_rank,
                "the_world": the_rank,
                "the_world_rank": the_rank,
                "qs_asia": qs_asia,
                "qs_asia_rank": qs_asia,
                "nirf_2025": nirf_band,
                "nirf_rank": rk.get("nirf_rank") or nirf_band,
                "nirf_rank_or_band": nirf_band,
                "naac_grade": rk.get("naac_grade"),
                "naac_cgpa": rk.get("naac_cgpa"),
                "national_rank": rk.get("national_rank"),
                "state_rank": rk.get("state_rank"),
                "ranking_summary": rk.get("ranking_summary", ""),
            }
            
            # Normalize placements dictionary
            pl_comp = pl.get("salary_comparison") or pl.get("placement_comparison_last_3_years") or []
            top_rec = pl.get("top_recruiters") or pl.get("top_employers") or []
            pl_highlights = pl.get("highlights_summary") or pl.get("notable_achievements_callout") or ""
            
            doc = {
                "college_name": college_name,
                "country": country,
                "location": ov.get("location", ""),
                "about": ov.get("about") or ov.get("summary", ""),
                "summary": ov.get("summary") or ov.get("about", ""),
                "established": ov.get("established"),
                "institution_type": ov.get("institution_type", ""),
                "website": ov.get("website", ""),
                "campus_area": ov.get("campus_area", ""),
                "recognition": ov.get("recognition", ""),
                "accreditations": ov.get("accreditations", []),
                "affiliations": ov.get("affiliations", []),
                "contact_info": ov.get("contact_info", {}),
                "faculty_staff_detail": ov.get("faculty_staff_detail", {}),
                "infrastructure": ov.get("infrastructure") or camp.get("academic_and_labs", []),
                "hostel_details": ov.get("hostel_details") or camp.get("hostels_and_accommodation", {}),
                "library_details": ov.get("library_details") or camp.get("digital_library", {}),
                "transport_details": ov.get("transport_details") or camp.get("transport_and_connectivity", {}),
                
                "rankings": rk_normalized,
                "rankings_history": rk.get("five_year_ranking_path", []),
                
                "placements": pl,
                "placement_comparison_last_3_years": pl_comp,
                "gender_based_placement_last_3_years": pl.get("gender_based_placements", []),
                "sector_wise_placement_last_3_years": pl.get("sector_breakdown", []),
                "top_recruiters": top_rec,
                "placement_highlights": pl_highlights,
                
                "fees": fe,
                "fees_by_year": files_data.get("fees.json", {}).get("fees_by_year", []),
                "scholarships_detail": sch,
                
                "student_statistics_detail": st_dem,
                
                "ug_programs": ug_progs,
                "pg_programs": pg_progs,
                "phd_programs": phd_progs,
                "departments": dept_names,
                
                "files": files_data,
                
                "approval_status": "approved",
                "created_at": datetime.now(timezone.utc),
                "updated_at": datetime.now(timezone.utc)
            }
            
            ops.append(UpdateOne(
                {"college_name": college_name},
                {"$set": doc},
                upsert=True
            ))
            
            if len(ops) >= batch_size:
                res = coll.bulk_write(ops, ordered=False)
                inserted_count += (res.upserted_count + res.modified_count)
                ops = []
                print(f"[{idx}/{total_colleges}] Progress: {inserted_count} colleges written ({idx*100//total_colleges}%)...")
                
        except Exception as e:
            print(f"Error processing {folder}: {e}")
            
    if ops:
        res = coll.bulk_write(ops, ordered=False)
        inserted_count += (res.upserted_count + res.modified_count)
        
    duration = time.time() - start_time
    print(f"\nCompleted! Ingested {inserted_count} colleges into MongoDB in {duration:.1f} seconds.")
    print(f"Total documents in college_details: {coll.count_documents({})}")

if __name__ == "__main__":
    main()
