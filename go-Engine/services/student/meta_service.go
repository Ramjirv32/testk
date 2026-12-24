package studentsvc

import (
	"context"
	"sort"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// disciplineSeed is the canonical course list for the survey dropdown. It is
// written to the `disciplines` collection on first request, and the keywords
// drive the shortlist matcher against college_details text fields.
var disciplineSeed = []models.Discipline{
	{ID: "accounting-finance", Name: "Accounting & Finance", Keywords: []string{"accounting", "finance", "banking", "actuarial", "auditing", "financial management"}},
	{ID: "agriculture", Name: "Agriculture, Forestry & Food Science", Keywords: []string{"agriculture", "agribusiness", "forestry", "food science", "crop science", "horticulture", "agronomy"}},
	{ID: "architecture", Name: "Architecture & Built Environment", Keywords: []string{"architecture", "urban planning", "construction", "built environment", "landscape architecture", "real estate"}},
	{ID: "arts-humanities-history", Name: "Arts, Humanities & History", Keywords: []string{"arts", "fine arts", "humanities", "history", "philosophy", "classics", "archaeology", "heritage", "theology"}},
	{ID: "aviation", Name: "Aviation & Maritime Studies", Keywords: []string{"aviation", "aerospace", "maritime", "shipping", "nautical", "port management", "air transport"}},
	{ID: "biotechnology", Name: "Biological Sciences & Biotechnology", Keywords: []string{"biology", "biotechnology", "biochemistry", "microbiology", "genetics", "molecular biology"}},
	{ID: "business-management", Name: "Business, Management & Logistics", Keywords: []string{"business", "management", "mba", "commerce", "logistics", "supply chain", "operations", "entrepreneurship"}},
	{ID: "chemistry", Name: "Chemistry", Keywords: []string{"chemistry", "chemical science", "organic chemistry", "analytical chemistry"}},
	{ID: "computer-science", Name: "Computer Science & IT", Keywords: []string{"computer science", "computing", "information technology", "software", "informatics", "cybersecurity"}},
	{ID: "data-science-ai", Name: "Data Science & AI", Keywords: []string{"data science", "artificial intelligence", "machine learning", "analytics", "data engineering"}},
	{ID: "dentistry-allied-health", Name: "Dentistry & Allied Health", Keywords: []string{"dentistry", "dental", "orthodontics", "physiotherapy", "occupational therapy", "radiography", "optometry", "dietetics", "allied health"}},
	{ID: "design-arts", Name: "Design & Creative Arts", Keywords: []string{"design", "fine arts", "visual arts", "fashion", "animation", "music", "graphic design", "product design"}},
	{ID: "earth-marine-sciences", Name: "Earth & Marine Sciences", Keywords: []string{"geology", "earth science", "geophysics", "oceanography", "marine science", "geography", "atmospheric science"}},
	{ID: "economics", Name: "Economics & Econometrics", Keywords: []string{"economics", "econometrics", "macroeconomics", "microeconomics", "development economics"}},
	{ID: "education", Name: "Education & Teaching", Keywords: []string{"education", "teaching", "pedagogy", "curriculum", "teacher training"}},
	{ID: "engineering", Name: "Engineering", Keywords: []string{"engineering", "mechanical", "electrical", "civil engineering", "aerospace", "chemical engineering", "robotics"}},
	{ID: "environmental-science", Name: "Environmental Science & Sustainability", Keywords: []string{"environment", "sustainability", "climate", "ecology", "conservation", "renewable energy", "environmental policy"}},
	{ID: "hospitality-tourism", Name: "Hospitality, Tourism & Event Management", Keywords: []string{"hospitality", "tourism", "hotel management", "culinary", "event management", "travel"}},
	{ID: "interdisciplinary-liberal", Name: "Interdisciplinary & Liberal Studies", Keywords: []string{"liberal arts", "interdisciplinary", "general studies", "global studies", "integrated studies", "honors"}},
	{ID: "languages-literature", Name: "Languages, Literature & Linguistics", Keywords: []string{"language", "languages", "literature", "linguistics", "translation", "english", "foreign languages", "comparative literature"}},
	{ID: "law", Name: "Law & Legal Studies", Keywords: []string{"law", "legal", "jurisprudence", "legal studies", "human rights"}},
	{ID: "library-information", Name: "Library, Information & Museum Studies", Keywords: []string{"library science", "information science", "archival studies", "museum studies", "cultural heritage", "information management"}},
	{ID: "mathematics", Name: "Mathematics & Statistics", Keywords: []string{"mathematics", "statistics", "applied maths", "actuarial science", "operations research"}},
	{ID: "media-communication", Name: "Media, Journalism & Communication", Keywords: []string{"media", "communication", "journalism", "public relations", "broadcasting", "digital media"}},
	{ID: "medicine-health", Name: "Medicine & Clinical Sciences", Keywords: []string{"medicine", "medical", "surgery", "clinical", "health sciences", "cardiology", "oncology", "pediatrics"}},
	{ID: "nursing", Name: "Nursing & Midwifery", Keywords: []string{"nursing", "midwifery", "nurse", "patient care"}},
	{ID: "pharmacy", Name: "Pharmacy & Pharmaceutical Sciences", Keywords: []string{"pharmacy", "pharmaceutical", "pharmacology", "pharmaceutics", "clinical pharmacy"}},
	{ID: "physics", Name: "Physics & Astronomy", Keywords: []string{"physics", "astronomy", "astrophysics", "quantum physics", "particle physics"}},
	{ID: "psychology", Name: "Psychology & Behavioral Sciences", Keywords: []string{"psychology", "cognitive science", "behavioural science", "behavioral science", "counseling", "psychotherapy"}},
	{ID: "public-health", Name: "Public Health & Social Work", Keywords: []string{"public health", "epidemiology", "health policy", "social work", "welfare", "community health"}},
	{ID: "social-sciences", Name: "Social Sciences & Politics", Keywords: []string{"sociology", "political science", "politics", "international relations", "anthropology", "public policy", "governance"}},
	{ID: "sports-exercise", Name: "Sports & Exercise Science", Keywords: []string{"sports science", "exercise science", "kinesiology", "physical education", "sport management", "sports medicine", "coaching"}},
	{ID: "veterinary-animal", Name: "Veterinary & Animal Sciences", Keywords: []string{"veterinary", "animal science", "zoology", "animal husbandry", "wildlife", "veterinary medicine"}},
}

// GetSurveyMeta returns the country and discipline dropdown data. Countries are
// the distinct values present in the Find Your Fit catalog so every option can
// produce a non-empty shortlist.
func GetSurveyMeta() (*models.SurveyMeta, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	coll := config.FindFitCollection
	if coll == nil {
		coll = config.CollegeCollection
	}
	rawCountries, err := coll.Distinct(ctx, "country", bson.M{
		"approval_status": bson.M{"$in": []interface{}{"approved", "pending"}},
	})
	if err != nil {
		return nil, err
	}

	countries := make([]models.Option, 0, len(rawCountries))
	for _, c := range rawCountries {
		name, ok := c.(string)
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" || strings.EqualFold(name, "Unverified") {
			continue
		}
		countries = append(countries, models.Option{ID: name, Name: name})
	}
	sort.Slice(countries, func(i, j int) bool { return countries[i].Name < countries[j].Name })

	disciplines, err := listDisciplines(ctx)
	if err != nil {
		return nil, err
	}

	return &models.SurveyMeta{Countries: countries, Disciplines: disciplines}, nil
}

func listDisciplines(ctx context.Context) ([]models.Option, error) {
	// Repair/seed missing categories even when the collection already has rows:
	// a release can add new taxonomy entries without wiping admin edits.
	for _, d := range disciplineSeed {
		doc := bson.M{"_id": d.ID, "name": d.Name, "keywords": d.Keywords, "status": 1}
		if _, err := config.DisciplinesCollection.UpdateOne(ctx,
			bson.M{"_id": d.ID},
			bson.M{"$setOnInsert": doc},
			options.Update().SetUpsert(true),
		); err != nil {
			return nil, err
		}
	}

	cur, err := config.DisciplinesCollection.Find(ctx, bson.M{"status": 1},
		options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var rows []models.Discipline
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}

	options_ := make([]models.Option, 0, len(rows))
	for _, d := range rows {
		options_ = append(options_, models.Option{ID: d.ID, Name: d.Name})
	}
	return options_, nil
}

// disciplineKeywords resolves a submitted discipline id (or name) into the
// keyword list used by the shortlist matcher.
func disciplineKeywords(ctx context.Context, disciplineID string) (name string, keywords []string) {
	disciplineID = strings.TrimSpace(disciplineID)
	if disciplineID == "" {
		return "", nil
	}

	var d models.Discipline
	err := config.DisciplinesCollection.FindOne(ctx, bson.M{"_id": disciplineID}).Decode(&d)
	if err != nil {
		// Not a slug — maybe a free-text name. Fall back to a case-insensitive
		// name match, then to the raw value itself.
		err = config.DisciplinesCollection.FindOne(ctx,
			bson.M{"name": bson.M{"$regex": "^" + regexpQuote(disciplineID) + "$", "$options": "i"}}).Decode(&d)
	}
	if err != nil || d.Name == "" {
		return disciplineID, []string{disciplineID}
	}

	keywords = append([]string{d.Name}, d.Keywords...)
	// Long names ("Computer Science & IT") are poor regexes; keep short keywords.
	filtered := make([]string, 0, len(keywords))
	for _, k := range keywords {
		k = strings.TrimSpace(k)
		if k != "" && len(k) <= 40 {
			filtered = append(filtered, k)
		}
	}
	if len(filtered) == 0 {
		filtered = []string{d.Name}
	}
	return d.Name, filtered
}
