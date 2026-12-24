package aiagent

import "testing"

func TestPlannerConflictsWithDeterministic(t *testing.T) {
	// Known college + semantic plan -> conflict (must use section path).
	detKnown := Intent{Topic: "fees", CollegeQuery: "PSG"}
	semPlan := Intent{Topic: "fees"}
	if !plannerConflictsWithDeterministic(detKnown, RouteAgenticWorkflow, semPlan, "search_colleges_semantic") {
		t.Fatalf("expected known-college semantic hijack to conflict")
	}
	// Known college + section plan -> no conflict.
	if plannerConflictsWithDeterministic(detKnown, RouteAgenticWorkflow, semPlan, "get_college_section") {
		t.Fatalf("expected get_college_section plan to be accepted for known college")
	}

	// QS exact intent: wrong tool family conflicts.
	detQS := Intent{Topic: "qs_top", Year: 2026, Limit: 5}
	if !plannerConflictsWithDeterministic(detQS, RouteDeterministicQSTop, Intent{Topic: "college_list", Year: 2026, Limit: 5}, "list_colleges") {
		t.Fatalf("expected QS vs list family mismatch to conflict")
	}
	// QS exact intent: wrong year conflicts even with the right tool.
	if !plannerConflictsWithDeterministic(detQS, RouteDeterministicQSTop, Intent{Topic: "qs_top", Year: 2027, Limit: 5}, "query_qs_rankings") {
		t.Fatalf("expected QS year mismatch to conflict")
	}
	// QS exact intent: matching year/limit/tool -> no conflict.
	if plannerConflictsWithDeterministic(detQS, RouteDeterministicQSTop, Intent{Topic: "qs_top", Year: 2026, Limit: 5}, "query_qs_rankings") {
		t.Fatalf("expected matching QS plan to be accepted")
	}

	// List intent: missing explicit country in plan conflicts.
	detList := Intent{Topic: "college_list", Country: "India", Limit: 5}
	if !plannerConflictsWithDeterministic(detList, RouteDeterministicCollegeList, Intent{Topic: "college_list", Limit: 5}, "list_colleges") {
		t.Fatalf("expected missing-country list plan to conflict")
	}
	if plannerConflictsWithDeterministic(detList, RouteDeterministicCollegeList, Intent{Topic: "college_list", Country: "India", Limit: 5}, "list_colleges") {
		t.Fatalf("expected matching list plan to be accepted")
	}

	// Personal intent: non-auth tool conflicts.
	detAuth := Intent{Topic: "recommendation", NeedsAuth: true}
	if !plannerConflictsWithDeterministic(detAuth, RouteAgenticWorkflow, Intent{Topic: "qs_top"}, "query_qs_rankings") {
		t.Fatalf("expected personal vs QS family mismatch to conflict")
	}
	if plannerConflictsWithDeterministic(detAuth, RouteAgenticWorkflow, Intent{Topic: "recommendation", NeedsAuth: true}, "evaluate_eligibility") {
		t.Fatalf("expected matching eligibility plan to be accepted")
	}

	// Fuzzy discovery (no deterministic family): planner wins, no conflict.
	detFuzzy := Intent{Topic: "overview"}
	if plannerConflictsWithDeterministic(detFuzzy, RouteAgenticWorkflow, Intent{Topic: "overview"}, "search_colleges_semantic") {
		t.Fatalf("expected fuzzy semantic plan to be accepted")
	}
}

func TestExactFieldsConflict(t *testing.T) {
	det := Intent{Year: 2026, Limit: 5, Country: "India"}
	if !exactFieldsConflict(det, Intent{Year: 2026, Limit: 10, Country: "India"}) {
		t.Fatalf("limit mismatch should conflict")
	}
	if !exactFieldsConflict(det, Intent{Year: 2026, Limit: 5, Country: "Canada"}) {
		t.Fatalf("country mismatch should conflict")
	}
	if exactFieldsConflict(det, Intent{Year: 2026, Limit: 5, Country: "India"}) {
		t.Fatalf("matching fields should not conflict")
	}
	// Unspecified deterministic fields are authoritative too: a plan that
	// invents a year/limit/country where the user specified none conflicts
	// (e.g. det Year 0 means "latest edition", not the planner's guessed year).
	if !exactFieldsConflict(Intent{}, Intent{Year: 2027}) {
		t.Fatalf("invented year against unspecified det should conflict")
	}
	if !exactFieldsConflict(Intent{Topic: "qs_top"}, Intent{Topic: "qs_top", IsGlobalFiltered: true}) {
		t.Fatalf("global_filtered drift should conflict")
	}
	if exactFieldsConflict(Intent{}, Intent{}) {
		t.Fatalf("identical empty intents should not conflict")
	}
}
