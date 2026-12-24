#!/usr/bin/env python3
import pymongo

def main():
    client = pymongo.MongoClient("mongodb://localhost:27017/")
    db = client["tru-main"]
    coll = db["college_details"]
    
    print("Deleting non-college dummy documents...")
    res_del = coll.delete_many({"college_name": {"$in": ["Logistics Packs", "Business Administration Division"]}})
    print(f"Deleted {res_del.deleted_count} dummy documents.")
    
    COUNTRY_CORRECTIONS = {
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

    GLOBAL_COLLEGE_COUNTRY_MAP = {
        'DeVry University Irving': 'United States',
        'DeVry University Pomona': 'United States',
        'DeVry University Orlando': 'United States',
        'DeVry University Addison': 'United States',
        'Devry University': 'United States',
        'DeVry University Kansas City': 'United States',
        'DeVry University Arlington': 'United States',
        'Deanza College': 'United States',
        'Foothill College': 'United States',
        'Boston University School of Public Health': 'United States',
        'Medical College of Georgia, Augusta University': 'United States',
        'University of the Incarnate Word': 'United States',
        'Augsburg University': 'United States',
        'Des Moines Des Moines, United States': 'United States',
        'University of the Virgin Islands': 'United States',
        'Moscow State University of Technologies and Management': 'Russia',
        'Sergo Ordzhonikidze Russian State University for Geological Prospecting': 'Russia',
        'Universidade Estadual do Norte Fluminense Darcy Ribeiro': 'Brazil',
        'Maltepe University': 'Turkey',
        'TRAKYA UNIVERSITY': 'Turkey',
        'Ordu University': 'Turkey',
        'Istinye University': 'Turkey',
        'Borys Grinchenko Kyiv Metropolitan University': 'Ukraine',
        'University of Southern Caribbean': 'Trinidad and Tobago',
        'The College of the Bahamas': 'Bahamas',
        'Institut supérieur de commerce et d\'administration des entreprises ISCAE': 'Morocco',
        'British-Kazakh University': 'Kazakhstan',
        'University Aruba': 'Aruba',
        'Northern Caribbean University': 'Jamaica',
        '中央戏剧学院': 'China',
        'Ross University, School of Medicine': 'Barbados',
        'BITS School of Management (BITSoM)': 'India',
        'School of Inspired Leadership': 'India',
        'Al Falah University': 'United Arab Emirates',
        'Study Sweden': 'Sweden',
        'Université des Antilles et de la Guyane': 'France',
        'Université d\'Evry-Val d\'Essonne': 'France',
    }

    print("Updating specific country mappings...")
    for old_c, new_c in COUNTRY_CORRECTIONS.items():
        res = coll.update_many({"country": old_c}, {"$set": {"country": new_c}})
        if res.modified_count > 0:
            print(f"  Mapped {old_c!r} -> {new_c!r}: {res.modified_count} docs")

    print("Updating Global colleges to their actual countries...")
    for col_name, cty in GLOBAL_COLLEGE_COUNTRY_MAP.items():
        res = coll.update_one({"college_name": col_name}, {"$set": {"country": cty}})
        if res.modified_count > 0:
            print(f"  Mapped {col_name!r} -> {cty!r}")

    # General cleanup: replace underscores with spaces and strip
    all_docs = coll.find({"country": {"$regex": "_"}}, {"country": 1})
    updated_underscore = 0
    for doc in all_docs:
        c = doc.get("country", "")
        clean_c = c.replace("_", " ").strip()
        coll.update_one({"_id": doc["_id"]}, {"$set": {"country": clean_c}})
        updated_underscore += 1
    if updated_underscore > 0:
        print(f"Updated {updated_underscore} documents with leftover underscores.")

    distinct_countries = sorted(coll.distinct("country"))
    print(f"\nFinal distinct country count: {len(distinct_countries)}")
    print("Countries:")
    print(", ".join(distinct_countries))

if __name__ == "__main__":
    main()
