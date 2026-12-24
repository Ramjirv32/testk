package aichat

import "testing"

func TestDetectTopic(t *testing.T) {
	cases := []struct{ msg, want string }{
		{"student stats of PSG College of Technology", "student_statistics"},
		{"What is the student statistics of Amrita?", "student_statistics"},
		{"how many students are there in University of Melbourne?", "student_statistics"},
		{"placements and average package of Melbourne", "placements"},
		{"What is the NIRF rank of Amrita Vishwa Vidyapeetham?", "rankings"},
		{"QS ranking of Konkuk University", "rankings"},
		{"fees for CSE at PSG", "fees"},
		{"scholarships available at Austral University?", "scholarships"},
		{"admission eligibility for ADA University", "admissions"},
		{"hostel facilities at Amrita", "campus"},
		{"departments in University of Melbourne", "departments"},
		{"courses offered by PSG College of Technology", "programs"},
		{"how many colleges do you have?", "count"},
		{"top QS universities", "top"},
		{"tell me about Amrita Vishwa Vidyapeetham", "overview"},
	}
	for _, c := range cases {
		if got := DetectTopic(c.msg); got != c.want {
			t.Errorf("DetectTopic(%q) = %q, want %q", c.msg, got, c.want)
		}
	}
}

func TestScoreCollegeMatch(t *testing.T) {
	psg := CollegeRef{Name: "PSG College of Technology", ShortName: "PSG"}
	if s := ScoreCollegeMatch("student stats of PSG College of Technology", psg); s < 82 {
		t.Errorf("full name score = %d, want >=82", s)
	}
	if s := ScoreCollegeMatch("student stats of PSG", psg); s < 88 {
		t.Errorf("acronym/short score = %d, want >=88", s)
	}
	amrita := CollegeRef{Name: "Amrita Vishwa Vidyapeetham", ShortName: "Amrita"}
	if s := ScoreCollegeMatch("NIRF rank of Amrita", amrita); s < 88 {
		t.Errorf("short name score = %d, want >=88", s)
	}
	kpr := CollegeRef{Name: "KPR Institute of Engineering and Technology"}
	if s := ScoreCollegeMatch("student stats of KPRIET", kpr); s < 82 {
		t.Errorf("kpriet alias score = %d, want >=82", s)
	}
	other := CollegeRef{Name: "University of Melbourne"}
	if s := ScoreCollegeMatch("placements of University of Melbourne", other); s != 100 {
		t.Errorf("contained name score = %d, want 100", s)
	}
	if s := ScoreCollegeMatch("fees of Oxford?", other); s >= 45 {
		t.Errorf("unrelated score = %d, want <45", s)
	}
}

func TestCountryDetection(t *testing.T) {
	countries := []string{"India", "United States", "Australia", "United Kingdom", "Germany"}
	if got, ok := findCountryInMessage("top colleges in India", countries); !ok || got != "India" {
		t.Errorf("findCountryInMessage India = %q,%v", got, ok)
	}
	// Longest match wins so "United States" beats a hypothetical "States".
	if got, ok := findCountryInMessage("best colleges in United States please", countries); !ok || got != "United States" {
		t.Errorf("findCountryInMessage US = %q,%v", got, ok)
	}
	if _, ok := findCountryInMessage("top colleges in Atlantis", countries); ok {
		t.Errorf("Atlantis should not match any DB country")
	}
	if got := countryPhrase("top colleges in Atlantis"); got != "Atlantis" {
		t.Errorf("countryPhrase Atlantis = %q", got)
	}
	if got := countryPhrase("top colleges in United States?"); got != "United States" {
		t.Errorf("countryPhrase US = %q", got)
	}
	if got := countryPhrase("how many colleges do you have in your database"); got != "" {
		t.Errorf("generic phrase should be empty, got %q", got)
	}
}

func TestSortRankedColleges(t *testing.T) {
	list := []rankedCollege{
		{ref: CollegeRef{Name: "Zeta Pending Ranked"}, qsRank: 5},
		{ref: CollegeRef{Name: "Alpha Approved Unranked"}, approved: true},
		{ref: CollegeRef{Name: "Beta Approved Ranked"}, qsRank: 50, approved: true},
		{ref: CollegeRef{Name: "Gamma Approved Ranked"}, qsRank: 10, approved: true},
	}
	sortRankedColleges(list)
	want := []string{"Gamma Approved Ranked", "Beta Approved Ranked", "Alpha Approved Unranked", "Zeta Pending Ranked"}
	for i, w := range want {
		if list[i].ref.Name != w {
			t.Errorf("position %d = %q, want %q (full: %+v)", i, list[i].ref.Name, w, list)
		}
	}
}

func TestFormatByKind(t *testing.T) {
	if got := formatByKind(87.5, "percent", ""); got != "87.5%" {
		t.Errorf("percent: %q", got)
	}
	if got := formatByKind("INR 11 LPA", "money", "INR"); got != "INR 11 LPA" {
		t.Errorf("money string: %q", got)
	}
	if got := formatByKind(31000.0, "number", ""); got != "31,000" {
		t.Errorf("number grouping: %q", got)
	}
	if v, ok := parseNum("INR 11 LPA"); !ok || v != 11 {
		t.Errorf("parseNum INR 11 LPA = %v,%v", v, ok)
	}
	// Numeric 0 is the scraper's "no data" placeholder, never a real stat card.
	if isPresent(0) || isPresent(0.0) {
		t.Errorf("zero should be treated as missing")
	}
	if got := formatByKind(0, "number", ""); got != "" {
		t.Errorf("zero number should format empty, got %q", got)
	}
	if got := formatByKind(map[string]interface{}{"total": 5}, "number", ""); got != "" {
		t.Errorf("map value should format empty for number kind, got %q", got)
	}
}

func TestBuildStudentStatsAmritaShape(t *testing.T) {
	doc := map[string]interface{}{
		"files": map[string]interface{}{
			"student_statistics.json": map[string]interface{}{
				"student_statistics": map[string]interface{}{
					"data": map[string]interface{}{
						"student_demographics": map[string]interface{}{
							"total_students":         31000.0,
							"undergraduate_students": 14034.0,
							"postgraduate_students":  5190.0,
							"demographics_history_3yr": []interface{}{
								map[string]interface{}{"year": 2026.0, "total_students": 31000.0},
								map[string]interface{}{"year": 2025.0, "total_students": 29000.0},
							},
						},
					},
				},
			},
		},
	}
	blocks, facts, _ := BuildBlocks("student_statistics", doc)
	if len(blocks) == 0 {
		t.Fatal("expected blocks for Amrita-shaped student stats")
	}
	found := false
	for _, f := range facts {
		if f == "Total students: 31,000" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected total fact, got %v", facts)
	}
}

func TestBuildRankingsSentenceValues(t *testing.T) {
	doc := map[string]interface{}{
		"files": map[string]interface{}{
			"rankings.json": map[string]interface{}{
				"rankings": map[string]interface{}{
					"qs_world_rank": "33 (QS Global MBA Rankings 2025); 54 (QS International Trade Ranking)",
					"state_rank":    "#1 Business School in Sydney / New South Wales (AFR BOSS 2026)",
					"five_year_ranking_path": []interface{}{
						map[string]interface{}{"year": 2027.0, "ranking_body": "QS Subject", "category": "International Trade", "rank_or_band": "54"},
					},
				},
			},
		},
	}
	blocks, facts, _ := BuildBlocks("rankings", doc)
	if len(blocks) == 0 {
		t.Fatal("expected ranking blocks")
	}
	joined := ""
	for _, f := range facts {
		joined += f + "\n"
	}
	if !contains(joined, "QS World Rank") {
		t.Errorf("expected QS fact, got %q", joined)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestMatchCountryName(t *testing.T) {
	counts := []countryCount{{Name: "India", Count: 150}, {Name: "United States", Count: 40}, {Name: "United Kingdom", Count: 20}}
	if got, ok := matchCountryName("  india ", counts); !ok || got != "India" {
		t.Errorf("india = %q,%v", got, ok)
	}
	if got, ok := matchCountryName("united  states", counts); !ok || got != "United States" {
		t.Errorf("united states = %q,%v", got, ok)
	}
	if _, ok := matchCountryName("Atlantis", counts); ok {
		t.Errorf("Atlantis should not match")
	}
	if _, ok := matchCountryName("", counts); ok {
		t.Errorf("empty should not match")
	}
}

func TestShortNameAndAliasMatching(t *testing.T) {
	amrita := CollegeRef{Name: "Amrita Vishwa Vidyapeetham"}
	if s := ScoreCollegeMatch("amrita fees", amrita); s < 70 {
		t.Errorf("partial name 'amrita fees' score = %d, want >=70", s)
	}
	if s := ScoreCollegeMatch("hostel facilities at Amrita", amrita); s < 70 {
		t.Errorf("query with filler words score = %d, want >=70", s)
	}
	if s := ScoreCollegeMatch("tell fees of amirtha vishwa vidyapeetham course wise and source link", amrita); s < 70 {
		t.Errorf("typo + filler query score = %d, want >=70", s)
	}
	psg := CollegeRef{Name: "PSG College of Technology"}
	if s := ScoreCollegeMatch("psg fees", psg); s < 88 {
		t.Errorf("psg fees score = %d, want >=88", s)
	}
	iitMadras := CollegeRef{Name: "Indian Institute of Technology Madras (IITM)"}
	if s := ScoreCollegeMatch("fees of IIT Madras", iitMadras); s < 96 {
		t.Errorf("IIT Madras alias score = %d, want >=96", s)
	}
	if s := ScoreCollegeMatch("iitm fees", iitMadras); s < 88 {
		t.Errorf("IITM acronym score = %d, want >=88", s)
	}
	nitTrichy := CollegeRef{Name: "National Institute of Technology, Tiruchirappalli"}
	if s := ScoreCollegeMatch("fees of NIT Trichy", nitTrichy); s < 96 {
		t.Errorf("NIT Trichy alias score = %d, want >=96", s)
	}
}

func TestAliasScoringDisambiguatesCampuses(t *testing.T) {
	vellore := buildCatalogEntry(CollegeRef{Name: "Vellore Institute of Technology (VIT), Vellore, India"})
	vitUniv := buildCatalogEntry(CollegeRef{Name: "VIT University"})
	idf := func(string) float64 { return 1 }

	msg := "fees of VIT Vellore"
	q := queryMatchTokens(msg)
	sVellore, _ := scoreCatalogEntry(fold(msg), vellore, q, idf)
	sVit, _ := scoreCatalogEntry(fold(msg), vitUniv, q, idf)
	if sVellore < 70 {
		t.Errorf("VIT Vellore: vellore=%d, want >=70 (vitUniv=%d)", sVellore, sVit)
	}
	if sVellore-sVit < 8 {
		t.Errorf("VIT Vellore margin = %d (vellore=%d vitUniv=%d), want >=8", sVellore-sVit, sVellore, sVit)
	}
}

func TestQueryMatchTokensDropFiller(t *testing.T) {
	got := queryMatchTokens("tell fees of Amrita college course wise and source link please")
	want := []string{"amrita"}
	if len(got) != len(want) || got[0] != want[0] {
		t.Errorf("queryMatchTokens = %v, want %v", got, want)
	}
}

func TestFormatPreferenceAndShaping(t *testing.T) {
	if got := detectFormatPreference("show fees in a table"); got != "table" {
		t.Errorf("table pref = %q", got)
	}
	if got := detectFormatPreference("show placements as a chart"); got != "chart" {
		t.Errorf("chart pref = %q", got)
	}
	if got := detectFormatPreference("fees of PSG"); got != "" {
		t.Errorf("default pref = %q", got)
	}
	blocks := []Block{
		{Type: "stat_cards"}, {Type: "table"}, {Type: "list"}, {Type: "bar_chart"},
	}
	gotT := shapeBlocksForFormat(blocks, "table")
	if len(gotT) != 2 || gotT[0].Type != "stat_cards" || gotT[1].Type != "table" {
		t.Errorf("table shaping = %+v", gotT)
	}
	gotC := shapeBlocksForFormat(blocks, "chart")
	if len(gotC) != 2 || gotC[1].Type != "bar_chart" {
		t.Errorf("chart shaping = %+v", gotC)
	}
	// No chart available -> leave blocks untouched.
	noChart := []Block{{Type: "stat_cards"}, {Type: "list"}}
	if got := shapeBlocksForFormat(noChart, "chart"); len(got) != 2 {
		t.Errorf("chart fallback = %+v", got)
	}
}

func TestCodeRequestDetection(t *testing.T) {
	code := []string{
		"write a python program to reverse a string",
		"generate code for a login page in react",
		"can you fix my javascript code",
		"debug my sql query",
		"write a function to sort an array",
	}
	for _, m := range code {
		if !detectCodeRequest(m) {
			t.Errorf("expected code request: %q", m)
		}
	}
	notCode := []string{
		"courses offered at Amrita Vishwa Vidyapeetham",
		"program fees of PSG College of Technology",
		"programs and departments of University of Melbourne",
		"placement details of VIT Vellore",
	}
	for _, m := range notCode {
		if detectCodeRequest(m) {
			t.Errorf("false code request: %q", m)
		}
	}
}

func TestOffTopicAndSmallTalk(t *testing.T) {
	if detectCodeRequest("tell me a joke") {
		t.Errorf("joke is not a code request")
	}
	if !detectOffTopic("tell me a joke") {
		t.Errorf("expected joke to be off-topic")
	}
	if !detectOffTopic("what is the capital of France") {
		t.Errorf("expected capital question to be off-topic")
	}
	if detectOffTopic("fees of PSG College of Technology") {
		t.Errorf("college query should not be off-topic")
	}
	if reply, ok := smallTalkReply("thanks"); !ok || reply == "" {
		t.Errorf("thanks should get a small-talk reply")
	}
	if _, ok := smallTalkReply("fees of PSG"); ok {
		t.Errorf("college query should not be small talk")
	}
}

func TestCutoffTopicDetection(t *testing.T) {
	if got := DetectTopic("what is the cutoff for PSG"); got != "admissions" {
		t.Errorf("cutoff topic = %q, want admissions", got)
	}
}

func TestBareIITDoesNotSelectOneCampus(t *testing.T) {
	kgp := CollegeRef{Name: "Indian Institute of Technology Kharagpur (IIT-KGP)"}
	for _, a := range buildAliases(kgp.Name, "") {
		if a.phrase == "iit" {
			t.Errorf("compound parenthetical acronym leaked bare 'iit' alias for Kharagpur")
		}
	}
	is := CollegeRef{Name: "Indian Institute of Technology (Indian School of Mines) Dhanbad"}
	if s := ScoreCollegeMatch("fees of IIT ISM Dhanbad", is); s < 70 {
		t.Errorf("IIT ISM Dhanbad score = %d, want >=70", s)
	}
}

func TestFuzzyDoesNotConflateDifferentColleges(t *testing.T) {
	hamdard := CollegeRef{Name: "Jamia Hamdard University"}
	if s := ScoreCollegeMatch("fees of Harvard University", hamdard); s >= 45 {
		t.Errorf("Harvard vs Jamia Hamdard score = %d, want <45", s)
	}
	normandie := CollegeRef{Name: "EM Normandie Business School", Location: "Oxford, England"}
	if s := ScoreCollegeMatch("fees of Oxford University", normandie); s >= 45 {
		t.Errorf("location-only Oxford match score = %d, want <45", s)
	}
	amrita := CollegeRef{Name: "Amrita Vishwa Vidyapeetham", Location: "Coimbatore, Tamil Nadu, India"}
	if s := ScoreCollegeMatch("fees of amrita coimbatore", amrita); s < 70 {
		t.Errorf("name+location match score = %d, want >=70", s)
	}
	if s := ScoreCollegeMatch("amritha fees", amrita); s < 70 {
		t.Errorf("typo amritha score = %d, want >=70", s)
	}
}
