package collegesvc

import (
	"fmt"
	"strings"

	"gobackend/models"
)

// DeepSeekSections lists the seven extraction sections produced by the
// deepseek-api pipeline. Each entry maps to one JSON schema in the repo root.
var DeepSeekSections = []string{
	"overview",
	"admissions",
	"campus",
	"fees",
	"scholarships",
	"student_statistics",
	"placements",
	"rankings",
}

// BuildDeepSeekStats converts the eight raw DeepSeek section documents into the
// flat models.CollegeStats contract that the existing API/UI consumes, while
// keeping the untouched schema payloads in stats.DeepSeek.
func BuildDeepSeekStats(
	collegeName string,
	country string,
	location string,
	sections map[string]map[string]interface{},
) *models.CollegeStats {
	stats := &models.CollegeStats{
		CollegeName: strings.TrimSpace(collegeName),
		Country:     strings.TrimSpace(country),
		Location:    strings.TrimSpace(location),
		DeepSeek:    make(map[string]interface{}),
	}

	for name, doc := range sections {
		if doc == nil {
			continue
		}
		stats.DeepSeek[name] = doc
	}

	mapDeepSeekIdentity(stats, sections)
	mapDeepSeekOverview(stats, sections)
	mapDeepSeekCampus(stats, sections)
	mapDeepSeekStudentStats(stats, sections)
	mapDeepSeekFees(stats, sections)
	mapDeepSeekScholarships(stats, sections)
	mapDeepSeekPlacements(stats, sections)
	mapDeepSeekRankings(stats, sections)

	return stats
}

func sectionBody(sections map[string]map[string]interface{}, section, key string) map[string]interface{} {
	doc := sections[section]
	if doc == nil {
		return nil
	}
	if body, ok := doc[key].(map[string]interface{}); ok {
		return body
	}
	return nil
}

func mapDeepSeekIdentity(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	overviewDoc := sections["overview"]
	if overviewDoc != nil {
		if v := dsString(overviewDoc, "college_name"); v != "" && stats.CollegeName == "" {
			stats.CollegeName = v
		}
		if v := dsString(overviewDoc, "country"); v != "" && stats.Country == "" {
			stats.Country = v
		}
	}
	placementsDoc := sections["placements"]
	if placementsDoc != nil {
		if v := dsString(placementsDoc, "institution_name"); v != "" && stats.CollegeName == "" {
			stats.CollegeName = v
		}
		if v := dsString(placementsDoc, "country"); v != "" && stats.Country == "" {
			stats.Country = v
		}
		if v := dsString(placementsDoc, "state"); v != "" && stats.Location == "" {
			stats.Location = v
		}
	}
	ssDoc := sections["student_statistics"]
	if ssDoc != nil {
		if v := dsString(ssDoc, "college_name"); v != "" && stats.CollegeName == "" {
			stats.CollegeName = v
		}
		if v := dsString(ssDoc, "country"); v != "" && stats.Country == "" {
			stats.Country = v
		}
	}
}

func mapDeepSeekOverview(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	ov := sectionBody(sections, "overview", "overview")
	if ov == nil {
		return
	}

	stats.ShortName = firstNonEmpty(stats.ShortName, dsString(ov, "short_name"))
	stats.About = firstNonEmpty(stats.About, dsString(ov, "about"))
	stats.Summary = firstNonEmpty(stats.Summary, dsString(ov, "summary"))
	stats.Website = firstNonEmpty(stats.Website, dsString(ov, "website"))
	stats.Location = firstNonEmpty(stats.Location, dsString(ov, "location"))
	stats.Recognition = firstNonEmpty(stats.Recognition, dsString(ov, "recognition"))
	stats.CampusArea = firstNonEmpty(stats.CampusArea, dsString(ov, "campus_area"))
	stats.InstitutionType = firstNonEmpty(stats.InstitutionType, dsString(ov, "institution_type"))
	if stats.Established == 0 {
		stats.Established = dsInt(ov, "established")
	}

	if acc := dsSlice(ov, "accreditations"); len(acc) > 0 {
		stats.Accreditations = nil
		for _, raw := range acc {
			m, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			stats.Accreditations = append(stats.Accreditations, models.Accreditation{
				Body:  dsString(m, "body"),
				Grade: m["grade"],
				Year:  m["year"],
			})
		}
	}
	if aff := dsStringSlice(ov, "affiliations"); len(aff) > 0 {
		stats.Affiliations = aff
	}
	if contact := dsMap(ov, "contact_info"); contact != nil {
		stats.ContactInfo = models.ContactInfo{
			Phone:   dsString(contact, "phone"),
			Email:   dsString(contact, "email"),
			Address: dsString(contact, "address"),
		}
	}
	if infra := dsSlice(ov, "infrastructure"); len(infra) > 0 {
		stats.Infrastructure = dsInfraItems(infra)
	}
	if hostel := dsMap(ov, "hostel_details"); hostel != nil {
		stats.HostelDetails = models.HostelDetails{
			Available:     hostel["available"],
			TotalCapacity: hostel["total_capacity"],
			Type:          hostel["type"],
		}
	}
	if lib := dsMap(ov, "library_details"); lib != nil {
		stats.LibraryDetails = models.LibraryDetails{
			TotalBooks: lib["total_books"],
			Journals:   lib["journals"],
			EResources: lib["e_resources"],
			AreaSqft:   lib["area_sqft"],
		}
	}
	if transport := dsMap(ov, "transport_details"); transport != nil {
		stats.TransportDetails = models.TransportDetails{
			Buses:  transport["buses"],
			Routes: transport["routes"],
		}
	}
	if faculty := dsMap(ov, "faculty_staff_detail"); faculty != nil {
		stats.FacultyStaffDetail = models.FacultyStaffDetail{
			TotalFaculty:        dsInt(faculty, "total_faculty"),
			StudentFacultyRatio: dsFloat(faculty, "student_faculty_ratio"),
			PhDFacultyPercent:   dsFloat(faculty, "phd_faculty_percent"),
		}
	}
	if counts := dsMap(ov, "course_counts"); counts != nil {
		if stats.StudentStatsDetail.TotalUGCourses == 0 {
			stats.StudentStatsDetail.TotalUGCourses = dsInt(counts, "total_ug_courses")
		}
		if stats.StudentStatsDetail.TotalPGCourses == 0 {
			stats.StudentStatsDetail.TotalPGCourses = dsInt(counts, "total_pg_courses")
		}
		if stats.StudentStatsDetail.TotalPhDCourses == 0 {
			stats.StudentStatsDetail.TotalPhDCourses = dsInt(counts, "total_phd_courses")
		}
	}
}

func mapDeepSeekCampus(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	campus := sectionBody(sections, "campus", "campus")
	if campus == nil {
		return
	}

	if facilities := dsSlice(campus, "facilities"); len(facilities) > 0 {
		items := make([]models.InfraItem, 0, len(facilities))
		for _, raw := range facilities {
			m, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			items = append(items, models.InfraItem{
				Facility: dsString(m, "name"),
				Details:  dsString(m, "description"),
			})
		}
		if len(items) > 0 {
			stats.Infrastructure = items
		}
	} else if labs := dsSlice(campus, "academic_and_labs"); len(labs) > 0 {
		stats.Infrastructure = dsInfraItems(labs)
	}

	if hostels := dsMap(campus, "hostels_and_accommodation"); hostels != nil {
		available := true
		if blocks, ok := hostels["blocks"].([]interface{}); ok && len(blocks) == 0 {
			available = false
		}
		stats.HostelDetails = models.HostelDetails{
			Available:     available,
			TotalCapacity: hostels["total_capacity"],
			Type:          dsString(hostels, "total_capacity") + " beds",
		}
	}

	if lib := dsMap(campus, "digital_library"); lib != nil {
		stats.LibraryDetails = models.LibraryDetails{
			TotalBooks: lib["print_volumes"],
			Journals:   strings.Join(dsStringSlice(lib, "e_journals_subscriptions"), ", "),
			EResources: strings.Join(dsStringSlice(lib, "features"), ", "),
		}
	}

	if transport := dsMap(campus, "transport_and_connectivity"); transport != nil {
		stats.TransportDetails = models.TransportDetails{
			Buses:  transport["fleet_count"],
			Routes: transport["coverage"],
		}
	}
}

func mapDeepSeekStudentStats(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	ss := sectionBody(sections, "student_statistics", "student_statistics")
	if ss == nil {
		return
	}
	data := dsMap(ss, "data")
	if data == nil {
		return
	}
	dem := dsMap(data, "student_demographics")
	if dem == nil {
		return
	}

	detail := stats.StudentStatsDetail
	if v := dsInt(dem, "total_students"); v > 0 {
		detail.TotalEnrollment = v
	}
	if v := dsInt(dem, "undergraduate_students"); v > 0 {
		detail.UGStudents = v
	}
	if v := dsInt(dem, "postgraduate_students"); v > 0 {
		detail.PGStudents = v
	}
	if v := dsInt(dem, "phd_researchers"); v > 0 {
		detail.PhDStudents = v
	}
	if gender := dsMap(dem, "gender_ratio"); gender != nil {
		if v := dsFloat(gender, "male_percent"); v > 0 {
			detail.MalePercent = v
		}
		if v := dsFloat(gender, "female_percent"); v > 0 {
			detail.FemalePercent = v
		}
	}
	stats.StudentStatsDetail = detail

	history := stats.StudentHistory
	if entries := dsSlice(dem, "demographics_history_3yr"); len(entries) > 0 {
		history.CountComparison = nil
		for _, raw := range entries {
			m, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			history.CountComparison = append(history.CountComparison, models.StudentCountEntry{
				Year:          m["year"],
				YearString:    dsString(m, "year"),
				TotalEnrolled: m["total_students"],
				UG:            m["undergraduate_students"],
				PG:            m["postgraduate_students"],
				PhD:           m["phd_researchers"],
			})
		}
	}
	history.GenderRatio = models.GenderRatioDetail{
		MalePercent:   detail.MalePercent,
		FemalePercent: detail.FemalePercent,
	}
	if diversity := dsMap(dem, "state_diversity"); diversity != nil {
		pct := dsFloat(diversity, "international")
		history.International = models.IntlStudents{
			InternationalPercent: pct,
			TotalCount:           int(float64(detail.TotalEnrollment) * pct / 100),
		}
	}
	stats.StudentHistory = history
}

func mapDeepSeekFees(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	doc := sections["fees"]
	if doc == nil {
		return
	}
	fees := dsMap(doc, "fees")
	if fees == nil {
		return
	}

	stats.Fees = models.FeesInfo{
		UG:            dsFeeGroup(fees, "UG"),
		PG:            dsFeeGroup(fees, "PG"),
		PhD:           dsFeeGroup(fees, "PhD"),
		HostelPerYear: dsString(fees, "hostel_per_year"),
		UGYearlyMin:   dsInt(fees, "ug_yearly_min"),
		UGYearlyMax:   dsInt(fees, "ug_yearly_max"),
		PGYearlyMin:   dsInt(fees, "pg_yearly_min"),
		PGYearlyMax:   dsInt(fees, "pg_yearly_max"),
		PhDYearlyMin:  dsInt(fees, "phd_yearly_min"),
		PhDYearlyMax:  dsInt(fees, "phd_yearly_max"),
	}
	stats.FeesNote = dsString(doc, "fees_note")

	if rows := dsSlice(doc, "fees_by_year"); len(rows) > 0 {
		stats.FeesByYear = nil
		for _, raw := range rows {
			m, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			stats.FeesByYear = append(stats.FeesByYear, models.FeesYearInfo{
				Year:          dsString(m, "year"),
				Amount:        m["per_year_local"],
				Details:       dsString(m, "program_type"),
				HostelPerYear: m["hostel_per_year_local"],
			})
		}
	}
}

func mapDeepSeekScholarships(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	doc := sections["scholarships"]
	if doc == nil {
		return
	}
	out := make([]models.ScholarshipItem, 0)
	seen := map[string]struct{}{}
	add := func(name string, amount interface{}, eligibility, provider string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, models.ScholarshipItem{
			Name: name, Amount: amount, Eligibility: eligibility, Provider: provider,
		})
	}
	// Older schema: [{name, amount, eligibility, provider}].
	for _, raw := range dsSlice(doc, "items") {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		add(dsString(m, "name"), m["amount"], dsString(m, "eligibility"), dsString(m, "provider"))
	}
	// Current schema: [[name, level, type, amount, eligibility, deadline, scope, url], ...].
	positional := func(row []interface{}, i int) string {
		if i >= 0 && i < len(row) {
			if s, ok := row[i].(string); ok {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	for _, raw := range dsSlice(doc, "scholarships") {
		switch row := raw.(type) {
		case map[string]interface{}:
			add(dsString(row, "name"), row["amount"], dsString(row, "eligibility"), dsString(row, "provider"))
		case []interface{}:
			var amount interface{}
			if len(row) > 3 {
				amount = row[3]
			}
			provider := positional(row, 1)
			add(positional(row, 0), amount, positional(row, 4), provider)
		}
	}
	// Government schemes are published as plain strings.
	for _, raw := range dsSlice(doc, "government_scholarships") {
		if text, ok := raw.(string); ok {
			add(text, nil, "", "Government")
		}
	}
	if len(out) > 0 {
		stats.ScholarshipsDetail = out
	}
}

func mapDeepSeekPlacements(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	doc := sections["placements"]
	if doc == nil {
		return
	}
	pl := dsMap(doc, "placements")
	if pl == nil {
		pl = doc
	}

	stats.Placements = models.PlacementInfo{
		Year:                  pl["latest_year"],
		LatestYear:            pl["latest_year"],
		HighestPackage:        pl["highest_package"],
		AveragePackage:        pl["average_package"],
		MedianPackage:         pl["median_package"],
		PackageCurrency:       firstNonEmpty(dsString(pl, "salary_currency"), dsString(doc, "salary_currency")),
		PlacementRatePercent:  pl["placement_rate_percent"],
		TotalStudentsPlaced:   pl["total_students_placed"],
		TotalCompaniesVisited: pl["companies_visited"],
		CompaniesVisited:      pl["companies_visited"],
		GraduateOutcomesNote:  dsString(pl, "highlights_summary"),
	}
	stats.PlacementHighlights = firstNonEmptyString(dsString(pl, "highlights_summary"), dsString(doc, "highlights_summary"))

	if rows := dsSlice(pl, "placement_statistics_3year"); len(rows) > 0 {
		stats.PlacementComparison = nil
		for _, raw := range rows {
			m, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			stats.PlacementComparison = append(stats.PlacementComparison, models.PlacementComp{
				Year:                  m["year"],
				YearString:            dsString(m, "year"),
				AveragePackage:        m["average_package"],
				HighestPackage:        m["highest_package"],
				MedianPackage:         m["median_package"],
				EmploymentRatePercent: m["placement_rate_percent"],
				PackageCurrency:       firstNonEmpty(dsString(m, "salary_currency"), stats.Placements.PackageCurrency),
			})
		}
	}

	if rows := dsSlice(pl, "sector_breakdown"); len(rows) > 0 {
		stats.SectorPlacement = nil
		for _, raw := range rows {
			m, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			stats.SectorPlacement = append(stats.SectorPlacement, models.SectorPlacement{
				Year:         m["year"],
				Sector:       dsString(m, "sector"),
				Companies:    m["companies_count"],
				KeyCompanies: m["key_companies"],
				Percent:      m["percentage"],
				Percentage:   m["percentage"],
			})
		}
	}

	if rows := dsSlice(pl, "gender_based_placements"); len(rows) > 0 {
		stats.GenderPlacement = nil
		for _, raw := range rows {
			m, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			stats.GenderPlacement = append(stats.GenderPlacement, models.GenderPlacement{
				Year:          m["year"],
				MalePlaced:    m["male_placed"],
				FemalePlaced:  m["female_placed"],
				MalePercent:   m["male_percent"],
				FemalePercent: m["female_percent"],
			})
		}
	}

	if recruiters := dsStringSlice(pl, "top_recruiters"); len(recruiters) > 0 {
		stats.TopRecruiters = recruiters
	} else if recruiters := dsStringSlice(pl, "top_employers"); len(recruiters) > 0 {
		stats.TopRecruiters = recruiters
	}
}

// MergeDeepSeekStats merges freshly extracted DeepSeek sections into an existing
// college record without clobbering fields that belong to other pipelines
// (UG/PG/PhD course files, departments, approvals, etc.).
func MergeDeepSeekStats(existing *models.CollegeStats, incoming *models.CollegeStats) *models.CollegeStats {
	if existing == nil {
		return incoming
	}
	if incoming == nil {
		return existing
	}

	if existing.CollegeName == "" {
		existing.CollegeName = incoming.CollegeName
	}
	if existing.Country == "" {
		existing.Country = incoming.Country
	}
	if existing.Location == "" {
		existing.Location = incoming.Location
	}

	existing.ShortName = firstNonEmpty(existing.ShortName, incoming.ShortName)
	existing.About = firstNonEmpty(existing.About, incoming.About)
	existing.Summary = firstNonEmpty(existing.Summary, incoming.Summary)
	existing.Website = firstNonEmpty(existing.Website, incoming.Website)
	existing.Recognition = firstNonEmpty(existing.Recognition, incoming.Recognition)
	existing.CampusArea = firstNonEmpty(existing.CampusArea, incoming.CampusArea)
	existing.InstitutionType = firstNonEmpty(existing.InstitutionType, incoming.InstitutionType)
	if existing.Established == 0 {
		existing.Established = incoming.Established
	}

	if len(incoming.Accreditations) > 0 {
		existing.Accreditations = incoming.Accreditations
	}
	if len(incoming.Affiliations) > 0 {
		existing.Affiliations = incoming.Affiliations
	}
	if incoming.ContactInfo.Phone != "" || incoming.ContactInfo.Email != "" || incoming.ContactInfo.Address != "" {
		existing.ContactInfo = incoming.ContactInfo
	}
	if len(incoming.Infrastructure) > 0 {
		existing.Infrastructure = incoming.Infrastructure
	}
	if incoming.HostelDetails.Type != "" || incoming.HostelDetails.TotalCapacity != nil {
		existing.HostelDetails = incoming.HostelDetails
	}
	if incoming.LibraryDetails.TotalBooks != nil {
		existing.LibraryDetails = incoming.LibraryDetails
	}
	if incoming.TransportDetails.Buses != nil {
		existing.TransportDetails = incoming.TransportDetails
	}
	if incoming.FacultyStaffDetail.TotalFaculty > 0 {
		existing.FacultyStaffDetail = incoming.FacultyStaffDetail
	}

	existing.StudentStatsDetail = mergeStudentStats(existing.StudentStatsDetail, incoming.StudentStatsDetail)
	if len(incoming.StudentHistory.CountComparison) > 0 {
		existing.StudentHistory.CountComparison = incoming.StudentHistory.CountComparison
	}
	if incoming.StudentHistory.GenderRatio.FemalePercent > 0 {
		existing.StudentHistory.GenderRatio = incoming.StudentHistory.GenderRatio
	}
	if incoming.StudentHistory.International.TotalCount > 0 {
		existing.StudentHistory.International = incoming.StudentHistory.International
	}

	if incoming.Fees.UG.PerYear != nil || incoming.Fees.PG.PerYear != nil || incoming.Fees.HostelPerYear != "" {
		existing.Fees = incoming.Fees
	}
	if len(incoming.FeesByYear) > 0 {
		existing.FeesByYear = incoming.FeesByYear
	}
	existing.FeesNote = firstNonEmpty(existing.FeesNote, incoming.FeesNote)

	if len(incoming.ScholarshipsDetail) > 0 {
		existing.ScholarshipsDetail = incoming.ScholarshipsDetail
	}

	if incoming.Placements.HighestPackage != nil || incoming.Placements.PlacementRatePercent != nil ||
		incoming.Placements.TotalStudentsPlaced != nil {
		existing.Placements = incoming.Placements
	}
	if len(incoming.PlacementComparison) > 0 {
		existing.PlacementComparison = incoming.PlacementComparison
	}
	if len(incoming.SectorPlacement) > 0 {
		existing.SectorPlacement = incoming.SectorPlacement
	}
	if len(incoming.GenderPlacement) > 0 {
		existing.GenderPlacement = incoming.GenderPlacement
	}
	if len(incoming.TopRecruiters) > 0 {
		existing.TopRecruiters = incoming.TopRecruiters
	}
	if incoming.PlacementHighlights != nil {
		existing.PlacementHighlights = incoming.PlacementHighlights
	}

	if incoming.Rankings.NationalRank != nil || incoming.Rankings.NIRFRank != nil ||
		incoming.Rankings.QSWorldRank != nil || incoming.Rankings.THEWorldRank != nil ||
		incoming.Rankings.NAACGrade != nil || incoming.Rankings.FiveYearRankingPath != nil ||
		incoming.Rankings.DepartmentRankings != nil || incoming.Rankings.RankingSummary != "" {
		existing.Rankings = incoming.Rankings
	}
	if len(incoming.RankingsHistory) > 0 {
		existing.RankingsHistory = incoming.RankingsHistory
	}

	if existing.DeepSeek == nil {
		existing.DeepSeek = make(map[string]interface{})
	}
	for section, payload := range incoming.DeepSeek {
		existing.DeepSeek[section] = payload
	}

	return existing
}

func mergeStudentStats(base, incoming models.StudentStatsDetail) models.StudentStatsDetail {
	if incoming.TotalEnrollment > 0 {
		base.TotalEnrollment = incoming.TotalEnrollment
	}
	if incoming.UGStudents > 0 {
		base.UGStudents = incoming.UGStudents
	}
	if incoming.PGStudents > 0 {
		base.PGStudents = incoming.PGStudents
	}
	if incoming.PhDStudents > 0 {
		base.PhDStudents = incoming.PhDStudents
	}
	if incoming.AnnualIntake > 0 {
		base.AnnualIntake = incoming.AnnualIntake
	}
	if incoming.MalePercent > 0 {
		base.MalePercent = incoming.MalePercent
	}
	if incoming.FemalePercent > 0 {
		base.FemalePercent = incoming.FemalePercent
	}
	if incoming.TotalUGCourses > 0 {
		base.TotalUGCourses = incoming.TotalUGCourses
	}
	if incoming.TotalPGCourses > 0 {
		base.TotalPGCourses = incoming.TotalPGCourses
	}
	if incoming.TotalPhDCourses > 0 {
		base.TotalPhDCourses = incoming.TotalPhDCourses
	}
	return base
}

func dsFeeGroup(fees map[string]interface{}, level string) models.FeeGroup {
	group := dsMap(fees, level)
	if group == nil {
		return models.FeeGroup{}
	}
	return models.FeeGroup{
		PerYear:              group["per_year"],
		DomesticPerYear:      group["domestic_per_year"],
		InternationalPerYear: group["international_per_year"],
		TotalCourse:          group["total_course"],
		Currency:             dsString(group, "currency"),
		Breakdown:            group["breakdown"],
	}
}

func dsInfraItems(raw []interface{}) []models.InfraItem {
	items := make([]models.InfraItem, 0, len(raw))
	for _, entry := range raw {
		m, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		facility := dsString(m, "facility")
		if facility == "" {
			facility = dsString(m, "name")
		}
		details := dsString(m, "details")
		if details == "" {
			details = dsString(m, "description")
		}
		if facility == "" && details == "" {
			continue
		}
		items = append(items, models.InfraItem{Facility: facility, Details: details})
	}
	return items
}

// ---- small JSON helpers (DeepSeek payloads decode numbers as float64) ----

func dsString(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%v", v)
	case int:
		return fmt.Sprintf("%d", v)
	}
	return ""
}

func dsInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case string:
		var parsed float64
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%f", &parsed); err == nil {
			return int(parsed)
		}
	}
	return 0
}

func dsFloat(m map[string]interface{}, key string) float64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		var parsed float64
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%f", &parsed); err == nil {
			return parsed
		}
	}
	return 0
}

func dsMap(m map[string]interface{}, key string) map[string]interface{} {
	if m == nil {
		return nil
	}
	if v, ok := m[key].(map[string]interface{}); ok {
		return v
	}
	return nil
}

func dsSlice(m map[string]interface{}, key string) []interface{} {
	if m == nil {
		return nil
	}
	if v, ok := m[key].([]interface{}); ok {
		return v
	}
	return nil
}

func dsStringSlice(m map[string]interface{}, key string) []string {
	raw := dsSlice(m, key)
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		if s, ok := entry.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func firstNonEmptyString(values ...string) interface{} {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return nil
}

func mapDeepSeekRankings(stats *models.CollegeStats, sections map[string]map[string]interface{}) {
	rankingsDoc := sections["rankings"]
	if rankingsDoc == nil {
		return
	}
	rkBody := sectionBody(sections, "rankings", "rankings")
	if rkBody == nil {
		rkBody = rankingsDoc
	}

	if rkBody != nil {
		if v := dsString(rkBody, "national_rank"); v != "" {
			stats.Rankings.NationalRank = v
		}
		if v := dsString(rkBody, "state_rank"); v != "" {
			stats.Rankings.StateRank = v
		}
		if v := dsString(rkBody, "qs_world_rank"); v != "" {
			stats.Rankings.QSWorldRank = v
			stats.Rankings.QSWorld = v
		}
		if v := dsString(rkBody, "the_world_rank"); v != "" {
			stats.Rankings.THEWorldRank = v
			stats.Rankings.THEWorld = v
		}
		if v := dsString(rkBody, "ranking_summary"); v != "" {
			stats.Rankings.RankingSummary = v
		}

		// Five year ranking path
		if pathList, ok := rkBody["five_year_ranking_path"].([]interface{}); ok {
			var pathEntries []map[string]interface{}
			for _, item := range pathList {
				if m, ok := item.(map[string]interface{}); ok {
					pathEntries = append(pathEntries, m)
					entry := models.RankingEntry{
						Year:        int(dsFloat(m, "year")),
						RankingBody: dsString(m, "ranking_body"),
						Rank:        m["rank_or_band"],
						Category:    dsString(m, "category"),
					}
					stats.RankingsHistory = append(stats.RankingsHistory, entry)
					if entry.RankingBody == "NIRF" && stats.Rankings.NIRFRank == nil {
						stats.Rankings.NIRFRank = entry.Rank
						stats.Rankings.NIRFRankBand = entry.Rank
						stats.Rankings.NIRF2025 = entry.Rank
					}
					if entry.RankingBody == "NAAC" && stats.Rankings.NAACGrade == nil {
						if grade := dsString(m, "naac_grade"); grade != "" {
							stats.Rankings.NAACGrade = grade
						} else if grade := dsString(m, "rank_or_band"); grade != "" {
							stats.Rankings.NAACGrade = grade
						}
					}
				}
			}
			stats.Rankings.FiveYearRankingPath = pathEntries
		}

		if depts, ok := rkBody["department_rankings"].([]interface{}); ok {
			var deptEntries []map[string]interface{}
			for _, d := range depts {
				if m, ok := d.(map[string]interface{}); ok {
					deptEntries = append(deptEntries, m)
				}
			}
			stats.Rankings.DepartmentRankings = deptEntries
		}

		if sources, ok := rkBody["data_sources"].([]interface{}); ok {
			var srcEntries []map[string]interface{}
			for _, s := range sources {
				if m, ok := s.(map[string]interface{}); ok {
					srcEntries = append(srcEntries, m)
				}
			}
			stats.Rankings.DataSources = srcEntries
		}
	}
}
