package models

import (
	"encoding/json"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsontype"
)

type CollegeStats struct {
	CollegeName     string   `json:"college_name" bson:"college_name"`
	SearchAliases   []string `json:"search_aliases,omitempty" bson:"search_aliases,omitempty"`
	ShortName       string   `json:"short_name" bson:"short_name"`
	Established     int      `json:"established" bson:"established"`
	InstitutionType string   `json:"institution_type" bson:"institution_type"`
	Country         string   `json:"country" bson:"country"`
	About           string   `json:"about" bson:"about"`
	Location        string   `json:"location" bson:"location"`
	Website         string   `json:"website" bson:"website"`
	Summary         string   `json:"summary" bson:"summary"`
	UGPrograms      []string `json:"ug_programs" bson:"ug_programs"`
	PGPrograms      []string `json:"pg_programs" bson:"pg_programs"`
	PhDPrograms     []string `json:"phd_programs" bson:"phd_programs"`

	// Complex Structured Data
	Rankings            CollegeRankings    `json:"rankings" bson:"rankings"`
	RankingsHistory     []RankingEntry     `json:"rankings_history" bson:"rankings_history"`
	GlobalRankingObj    GlobalRanking      `json:"global_ranking" bson:"global_ranking"` // rename to avoid conflict with string
	StudentStatsDetail  StudentStatsDetail `json:"student_statistics_detail" bson:"student_statistics_detail"`
	FacultyStaffDetail  FacultyStaffDetail `json:"faculty_staff_detail" bson:"faculty_staff_detail"`
	Placements          PlacementInfo      `json:"placements" bson:"placements"`
	PlacementComparison []PlacementComp    `json:"placement_comparison_last_3_years" bson:"placement_comparison_last_3_years"`
	GenderPlacement     []GenderPlacement  `json:"gender_based_placement_last_3_years" bson:"gender_based_placement_last_3_years"`
	SectorPlacement     []SectorPlacement  `json:"sector_wise_placement_last_3_years" bson:"sector_wise_placement_last_3_years"`
	TopRecruiters       []string           `json:"top_recruiters" bson:"top_recruiters"`
	PlacementHighlights interface{}        `json:"placement_highlights" bson:"placement_highlights"`

	Fees               FeesInfo          `json:"fees" bson:"fees"`
	FeesByYear         []FeesYearInfo    `json:"fees_by_year" bson:"fees_by_year"`
	FeesNote           string            `json:"fees_note" bson:"fees_note"`
	ScholarshipsDetail []ScholarshipItem `json:"scholarships_detail" bson:"scholarships_detail"`

	Infrastructure   []InfraItem      `json:"infrastructure" bson:"infrastructure"`
	HostelDetails    HostelDetails    `json:"hostel_details" bson:"hostel_details"`
	TransportDetails TransportDetails `json:"transport_details" bson:"transport_details"`
	LibraryDetails   LibraryDetails   `json:"library_details" bson:"library_details"`

	StudentHistory    StudentHistory  `json:"student_history" bson:"student_history"`
	Accreditations    []Accreditation `json:"accreditations" bson:"accreditations"`
	Affiliations      []string        `json:"affiliations" bson:"affiliations"`
	Recognition       string          `json:"recognition" bson:"recognition"`
	CampusArea        string          `json:"campus_area" bson:"campus_area"`
	ContactInfo       ContactInfo     `json:"contact_info" bson:"contact_info"`
	AdditionalDetails []string        `json:"additional_details_list" bson:"additional_details_list"`

	// Overview section fields from overview.json. They used to be dropped by
	// this struct, so the details page could not render them.
	KeyHighlights       []string    `json:"key_highlights,omitempty" bson:"key_highlights,omitempty"`
	VisionMission       interface{} `json:"vision_mission,omitempty" bson:"vision_mission,omitempty"`
	ExecutiveLeadership interface{} `json:"executive_leadership,omitempty" bson:"executive_leadership,omitempty"`
	CourseCounts        interface{} `json:"course_counts,omitempty" bson:"course_counts,omitempty"`
	DataSources         interface{} `json:"data_sources,omitempty" bson:"data_sources,omitempty"`
	CampusType          string      `json:"campus_type,omitempty" bson:"campus_type,omitempty"`
	MottoOrVision       string      `json:"motto_or_vision,omitempty" bson:"motto_or_vision,omitempty"`
	StudentHistoryRaw   interface{} `json:"student_history_raw,omitempty" bson:"student_history_raw,omitempty"`

	// Legacy/Compat fields
	GlobalRanking          string          `json:"global_ranking_legacy" bson:"global_ranking_legacy"`
	Departments            []string        `json:"departments" bson:"departments"`
	StudentStatisticsItems []StatisticItem `json:"student_statistics_items,omitempty" bson:"student_statistics_items,omitempty"`
	StudentStatistics      interface{}     `json:"student_statistics" bson:"student_statistics"`
	AdditionalDetailsItems []StatisticItem `json:"additional_details" bson:"additional_details"`
	Sources                []string        `json:"sources" bson:"sources"`
	ValidationWarnings     []string        `json:"validation_warnings" bson:"validation_warnings"`

	ApprovalStatus string    `json:"approval_status" bson:"approval_status"`
	CreatedAt      time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" bson:"updated_at"`
	ApprovedAt     time.Time `json:"approved_at,omitempty" bson:"approved_at,omitempty"`
	ApprovedBy     string    `json:"approved_by,omitempty" bson:"approved_by,omitempty"`

	// Stores full schema JSON files (e.g., ug.json, pg.json, scholarships.json, etc.)
	Files map[string]interface{} `json:"files,omitempty" bson:"files,omitempty"`

	// Section completion counters used by list/picker responses. TotalFiles is
	// the 12-section contract; FilesCompleted is the real number of stored
	// section objects (computed by the aggregation, not hardcoded).
	TotalFiles     int `json:"total_files" bson:"total_files"`
	FilesCompleted int `json:"files_completed" bson:"files_completed"`

	// Stores full raw section output (including any extra fields beyond the typed struct)
	SerperSections map[string]interface{} `json:"serper_sections,omitempty" bson:"serper_sections,omitempty"`

	// Stores the raw 7-section payloads produced by the DeepSeek extraction pipeline,
	// exactly as returned by the DeepSeek API (overview, admissions, campus, fees,
	// scholarships, student_statistics, placements).
	DeepSeek map[string]interface{} `json:"deepseek,omitempty" bson:"deepseek,omitempty"`

	// Catch-all for any other fields not explicitly defined in the struct (e.g. root-level scraper data)
	RawData map[string]interface{} `json:"raw_data,omitempty" bson:",inline"`

	// Legacy Compatibility Fields (Top Level)
	LegacyGenderRatio        GenderRatio `json:"student_gender_ratio" bson:"student_gender_ratio"`
	LegacyInternationalCount int         `json:"international_students" bson:"international_students"`
	LegacyFacultyCount       int         `json:"faculty_staff" bson:"faculty_staff"`
}

type CollegeRankings struct {
	NIRF2025            interface{} `json:"nirf_2025" bson:"nirf_2025"`
	NIRF2024            interface{} `json:"nirf_2024" bson:"nirf_2024"`
	NIRFRank            interface{} `json:"nirf_rank" bson:"nirf_rank"`
	NIRFRankBand        interface{} `json:"nirf_rank_or_band,omitempty" bson:"nirf_rank_or_band,omitempty"`
	NAACGrade           interface{} `json:"naac_grade,omitempty" bson:"naac_grade,omitempty"`
	NAACCGPA            interface{} `json:"naac_cgpa,omitempty" bson:"naac_cgpa,omitempty"`
	QSWorld             interface{} `json:"qs_world" bson:"qs_world"`
	QSWorldRank         interface{} `json:"qs_world_rank,omitempty" bson:"qs_world_rank,omitempty"`
	QSAsia              interface{} `json:"qs_asia" bson:"qs_asia"`
	QSAsiaRank          interface{} `json:"qs_asia_rank,omitempty" bson:"qs_asia_rank,omitempty"`
	THEWorld            interface{} `json:"the_world" bson:"the_world"`
	THEWorldRank        interface{} `json:"the_world_rank,omitempty" bson:"the_world_rank,omitempty"`
	NationalRank        interface{} `json:"national_rank" bson:"national_rank"`
	StateRank           interface{} `json:"state_rank" bson:"state_rank"`
	LatestYear          interface{} `json:"latest_year,omitempty" bson:"latest_year,omitempty"`
	USNewsGlobal        interface{} `json:"us_news_global,omitempty" bson:"us_news_global,omitempty"`
	ARWU                interface{} `json:"arwu,omitempty" bson:"arwu,omitempty"`
	Webometrics         interface{} `json:"webometrics,omitempty" bson:"webometrics,omitempty"`
	RankingSummary      string      `json:"ranking_summary,omitempty" bson:"ranking_summary,omitempty"`
	FiveYearRankingPath interface{} `json:"five_year_ranking_path,omitempty" bson:"five_year_ranking_path,omitempty"`
	DepartmentRankings  interface{} `json:"department_rankings,omitempty" bson:"department_rankings,omitempty"`
	DataSources         interface{} `json:"data_sources,omitempty" bson:"data_sources,omitempty"`
}

type RankingEntry struct {
	Year        int         `json:"year" bson:"year"`
	RankingBody string      `json:"ranking_body" bson:"ranking_body"`
	Rank        interface{} `json:"rank" bson:"rank"`
	Category    string      `json:"category" bson:"category"`
}

type GlobalRanking struct {
	QSWorld      interface{} `json:"qs_world" bson:"qs_world"`
	THEWorld     interface{} `json:"the_world" bson:"the_world"`
	USNewsGlobal interface{} `json:"us_news_global" bson:"us_news_global"`
	ARWU         interface{} `json:"arwu" bson:"arwu"`
	Webometrics  interface{} `json:"webometrics" bson:"webometrics"`

	// Legacy raw string from old imported documents ("QS 100"). It is kept out
	// of the structured fields and re-emitted as a plain string below.
	Legacy string `json:"-" bson:"-"`
}

// UnmarshalBSONValue tolerates both scraper objects and legacy plain strings,
// so a mixed collection does not fail the whole list query.
func (g *GlobalRanking) UnmarshalBSONValue(t bsontype.Type, data []byte) error {
	raw := bson.RawValue{Type: t, Value: data}
	if t == bsontype.String {
		var str string
		if err := raw.Unmarshal(&str); err != nil {
			return err
		}
		*g = GlobalRanking{Legacy: str}
		return nil
	}
	type alias GlobalRanking
	var a alias
	if err := raw.Unmarshal(&a); err != nil {
		return err
	}
	*g = GlobalRanking(a)
	return nil
}

// UnmarshalJSON mirrors the BSON behaviour for admin edit payloads.
func (g *GlobalRanking) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		*g = GlobalRanking{Legacy: str}
		return nil
	}
	type alias GlobalRanking
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*g = GlobalRanking(a)
	return nil
}

// MarshalJSON keeps the API shape stable: legacy strings stay strings, while
// scraper documents keep their structured object.
func (g GlobalRanking) MarshalJSON() ([]byte, error) {
	if g.Legacy != "" {
		return json.Marshal(g.Legacy)
	}
	type alias GlobalRanking
	return json.Marshal(alias(g))
}

// MarshalBSONValue round-trips legacy strings as strings instead of turning
// them into an empty structured object.
func (g GlobalRanking) MarshalBSONValue() (bsontype.Type, []byte, error) {
	if g.Legacy != "" {
		return bson.MarshalValue(g.Legacy)
	}
	type alias GlobalRanking
	return bson.MarshalValue(alias(g))
}

type StudentStatsDetail struct {
	TotalEnrollment int     `json:"total_enrollment" bson:"total_enrollment"`
	UGStudents      int     `json:"ug_students" bson:"ug_students"`
	PGStudents      int     `json:"pg_students" bson:"pg_students"`
	PhDStudents     int     `json:"phd_students" bson:"phd_students"`
	AnnualIntake    int     `json:"annual_intake" bson:"annual_intake"`
	MalePercent     float64 `json:"male_percent" bson:"male_percent"`
	FemalePercent   float64 `json:"female_percent" bson:"female_percent"`
	TotalUGCourses  int     `json:"total_ug_courses" bson:"total_ug_courses"`
	TotalPGCourses  int     `json:"total_pg_courses" bson:"total_pg_courses"`
	TotalPhDCourses int     `json:"total_phd_courses" bson:"total_phd_courses"`
	DataYear        int     `json:"data_year,omitempty" bson:"data_year,omitempty"`
}

type FacultyStaffDetail struct {
	TotalFaculty        int     `json:"total_faculty" bson:"total_faculty"`
	StudentFacultyRatio float64 `json:"student_faculty_ratio" bson:"student_faculty_ratio"`
	PhDFacultyPercent   float64 `json:"phd_faculty_percent" bson:"phd_faculty_percent"`
}

type PlacementInfo struct {
	Year                  interface{} `json:"year" bson:"year"`
	LatestYear            interface{} `json:"latest_year,omitempty" bson:"latest_year,omitempty"`
	HighestPackage        interface{} `json:"highest_package" bson:"highest_package"`
	AveragePackage        interface{} `json:"average_package" bson:"average_package"`
	MedianPackage         interface{} `json:"median_package" bson:"median_package"`
	PackageCurrency       string      `json:"package_currency" bson:"package_currency"`
	PlacementRatePercent  interface{} `json:"placement_rate_percent" bson:"placement_rate_percent"`
	TotalStudentsPlaced   interface{} `json:"total_students_placed" bson:"total_students_placed"`
	TotalCompaniesVisited interface{} `json:"total_companies_visited" bson:"total_companies_visited"`
	CompaniesVisited      interface{} `json:"companies_visited,omitempty" bson:"companies_visited,omitempty"`
	GraduateOutcomesNote  string      `json:"graduate_outcomes_note" bson:"graduate_outcomes_note"`
}

type PlacementComp struct {
	Year                  interface{} `json:"year" bson:"year"`
	YearString            string      `json:"year_string" bson:"year_string"`
	AveragePackage        interface{} `json:"average_package" bson:"average_package"`
	HighestPackage        interface{} `json:"highest_package" bson:"highest_package"`
	MedianPackage         interface{} `json:"median_package" bson:"median_package"`
	EmploymentRatePercent interface{} `json:"employment_rate_percent" bson:"employment_rate_percent"`
	PackageCurrency       string      `json:"package_currency" bson:"package_currency"`
}

type GenderPlacement struct {
	Year          interface{} `json:"year" bson:"year"`
	MalePlaced    interface{} `json:"male_placed" bson:"male_placed"`
	FemalePlaced  interface{} `json:"female_placed" bson:"female_placed"`
	MalePercent   interface{} `json:"male_percent" bson:"male_percent"`
	FemalePercent interface{} `json:"female_percent" bson:"female_percent"`
}

type SectorPlacement struct {
	Year         interface{} `json:"year" bson:"year"`
	Sector       string      `json:"sector" bson:"sector"`
	Companies    interface{} `json:"companies" bson:"companies"`
	KeyCompanies interface{} `json:"key_companies,omitempty" bson:"key_companies,omitempty"`
	Percent      interface{} `json:"percent" bson:"percent"`
	Percentage   interface{} `json:"percentage,omitempty" bson:"percentage,omitempty"`
}

func (s *SectorPlacement) UnmarshalBSONValue(t bsontype.Type, data []byte) error {
	if t == bsontype.String {
		var str string
		raw := bson.RawValue{Type: t, Value: data}
		if err := raw.Unmarshal(&str); err != nil {
			return err
		}
		s.Sector = str
		return nil
	}
	if t == bsontype.EmbeddedDocument {
		type alias SectorPlacement
		var a alias
		raw := bson.RawValue{Type: t, Value: data}
		if err := raw.Unmarshal(&a); err != nil {
			return err
		}
		*s = SectorPlacement(a)
		if s.Companies == nil && s.KeyCompanies != nil {
			s.Companies = s.KeyCompanies
		}
		if s.Percent == nil && s.Percentage != nil {
			s.Percent = s.Percentage
		}
		return nil
	}
	return nil
}

type FeesInfo struct {
	UG            FeeGroup `json:"UG" bson:"UG"`
	PG            FeeGroup `json:"PG" bson:"PG"`
	PhD           FeeGroup `json:"PhD" bson:"PhD"`
	HostelPerYear string   `json:"hostel_per_year" bson:"hostel_per_year"`
	UGYearlyMin   int      `json:"ug_yearly_min" bson:"ug_yearly_min"`
	UGYearlyMax   int      `json:"ug_yearly_max" bson:"ug_yearly_max"`
	PGYearlyMin   int      `json:"pg_yearly_min" bson:"pg_yearly_min"`
	PGYearlyMax   int      `json:"pg_yearly_max" bson:"pg_yearly_max"`
	PhDYearlyMin  int      `json:"phd_yearly_min" bson:"phd_yearly_min"`
	PhDYearlyMax  int      `json:"phd_yearly_max" bson:"phd_yearly_max"`
}

type FeeGroup struct {
	PerYear              interface{} `json:"per_year" bson:"per_year"`
	DomesticPerYear      interface{} `json:"domestic_per_year,omitempty" bson:"domestic_per_year,omitempty"`
	InternationalPerYear interface{} `json:"international_per_year,omitempty" bson:"international_per_year,omitempty"`
	TotalCourse          interface{} `json:"total_course" bson:"total_course"`
	Currency             string      `json:"currency" bson:"currency"`
	Breakdown            interface{} `json:"breakdown,omitempty" bson:"breakdown,omitempty"`
}

type FeesYearInfo struct {
	Year               string      `json:"year" bson:"year"`
	Amount             interface{} `json:"amount,omitempty" bson:"amount,omitempty"`
	Details            string      `json:"details,omitempty" bson:"details,omitempty"`
	UG                 interface{} `json:"UG,omitempty" bson:"UG,omitempty"`
	PG                 interface{} `json:"PG,omitempty" bson:"PG,omitempty"`
	PhD                interface{} `json:"PhD,omitempty" bson:"PhD,omitempty"`
	HostelPerYear      interface{} `json:"hostel_per_year,omitempty" bson:"hostel_per_year,omitempty"`
	ProgramType        string      `json:"program_type,omitempty" bson:"program_type,omitempty"`
	FeeCategory        string      `json:"fee_category,omitempty" bson:"fee_category,omitempty"`
	PerYearLocal       interface{} `json:"per_year_local,omitempty" bson:"per_year_local,omitempty"`
	TotalCourseLocal   interface{} `json:"total_course_local,omitempty" bson:"total_course_local,omitempty"`
	HostelPerYearLocal interface{} `json:"hostel_per_year_local,omitempty" bson:"hostel_per_year_local,omitempty"`
	Currency           string      `json:"currency,omitempty" bson:"currency,omitempty"`
}

type ScholarshipItem struct {
	Name        string      `json:"name" bson:"name"`
	Amount      interface{} `json:"amount" bson:"amount"`
	Eligibility string      `json:"eligibility" bson:"eligibility"`
	Provider    string      `json:"provider" bson:"provider"`
}

type InfraItem struct {
	Facility string `json:"facility" bson:"facility"`
	Details  string `json:"details" bson:"details"`
}

type HostelDetails struct {
	Available     interface{} `json:"available" bson:"available"`
	BoysCapacity  interface{} `json:"boys_capacity" bson:"boys_capacity"`
	GirlsCapacity interface{} `json:"girls_capacity" bson:"girls_capacity"`
	TotalCapacity interface{} `json:"total_capacity" bson:"total_capacity"`
	Type          interface{} `json:"type" bson:"type"`
}

type TransportDetails struct {
	Buses  interface{} `json:"buses" bson:"buses"`
	Routes interface{} `json:"routes" bson:"routes"`
}

type LibraryDetails struct {
	TotalBooks interface{} `json:"total_books" bson:"total_books"`
	Journals   interface{} `json:"journals" bson:"journals"`
	EResources interface{} `json:"e_resources" bson:"e_resources"`
	AreaSqft   interface{} `json:"area_sqft" bson:"area_sqft"`
}

type StudentHistory struct {
	CountComparison     []StudentCountEntry `json:"student_count_comparison_last_3_years" bson:"student_count_comparison_last_3_years"`
	GenderRatio         GenderRatioDetail   `json:"student_gender_ratio" bson:"student_gender_ratio"`
	International       IntlStudents        `json:"international_students" bson:"international_students"`
	NotableFaculty      []FacultyMember     `json:"notable_faculty" bson:"notable_faculty"`
	FacultyAchievements string              `json:"faculty_achievements" bson:"faculty_achievements"`
}

type StudentCountEntry struct {
	Year          interface{} `json:"year" bson:"year"`
	YearString    string      `json:"year_string" bson:"year_string"`
	TotalEnrolled interface{} `json:"total_enrolled" bson:"total_enrolled"`
	UG            interface{} `json:"ug" bson:"ug"`
	PG            interface{} `json:"pg" bson:"pg"`
	PhD           interface{} `json:"phd" bson:"phd"`
}

type GenderRatioDetail struct {
	TotalMale     int     `json:"total_male" bson:"total_male"`
	TotalFemale   int     `json:"total_female" bson:"total_female"`
	MalePercent   float64 `json:"male_percent" bson:"male_percent"`
	FemalePercent float64 `json:"female_percent" bson:"female_percent"`
}

type IntlStudents struct {
	TotalCount           int      `json:"total_count" bson:"total_count"`
	CountriesRepresented []string `json:"countries_represented" bson:"countries_represented"`
	InternationalPercent float64  `json:"international_percent" bson:"international_percent"`
}

type FacultyMember struct {
	Name           string `json:"name" bson:"name"`
	Designation    string `json:"designation" bson:"designation"`
	Specialization string `json:"specialization" bson:"specialization"`
}

type Accreditation struct {
	Body  string      `json:"body" bson:"body"`
	Grade interface{} `json:"grade" bson:"grade"`
	Year  interface{} `json:"year" bson:"year"`
}

type ContactInfo struct {
	Phone   string `json:"phone" bson:"phone"`
	Email   string `json:"email" bson:"email"`
	Address string `json:"address" bson:"address"`
}

type GenderRatio struct {
	MalePercentage   int `json:"male_percentage" bson:"male_percentage"`
	FemalePercentage int `json:"female_percentage" bson:"female_percentage"`
}

type StatisticItem struct {
	Category string      `json:"category" bson:"category"`
	Value    interface{} `json:"value" bson:"value"`
}

// College Validation Structures
type CollegeValidationRequest struct {
	CollegeName string `json:"college_name"`
	Country     string `json:"country"`
	Location    string `json:"location"`
}

type CollegeValidationResponse struct {
	IsValid  bool   `json:"is_valid"`
	Name     string `json:"name"`
	Country  string `json:"country"`
	Location string `json:"location"`
	Error    string `json:"error,omitempty"`
	Reason   string `json:"reason,omitempty"`
}
