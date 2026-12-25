package aichat

import (
	"strings"
	"testing"
)

func TestSectionSources_HumanizesStringURLs(t *testing.T) {
	data := map[string]interface{}{
		"data_sources": []interface{}{
			"https://kpriet.ac.in/",
			"https://kpriet.ac.in/about",
			"https://kpriet.ac.in/about-us/vision-mission-quality-policy",
			"https://www.kpriet.ac.in/about", // duplicate normalized URL
		},
	}
	srcs := sectionSources(data)
	if len(srcs) != 3 {
		t.Fatalf("expected 3 unique sources, got %d: %+v", len(srcs), srcs)
	}
	for _, s := range srcs {
		if s.Title == "" || s.Title == "Official source" {
			t.Fatalf("expected meaningful source title, got %q for %s", s.Title, s.URL)
		}
	}
	if !strings.Contains(strings.ToLower(srcs[1].Title), "about") {
		t.Fatalf("expected /about title to contain 'about', got %q", srcs[1].Title)
	}
}

func TestBuildProgramsWithPref_UsesCourseNameAsSourceTitle(t *testing.T) {
	doc := map[string]interface{}{
		"ug_courses_detail": []interface{}{
			[]interface{}{
				"Artificial Intelligence and Data Science", "BTech", "4 years", "Dept CSE",
				"INR 50,000", nil, "10+2 PCM", "https://www.kpriet.ac.in/artificial-intelligence-and-data-science",
			},
			[]interface{}{
				"Computer Science and Business Systems", "BTech", "4 years", "Dept CSE",
				"INR 50,000", nil, "10+2 PCM", "https://www.kpriet.ac.in/csbs",
			},
		},
	}
	_, _, sources := buildProgramsWithPref(doc, "UG")
	if len(sources) != 2 {
		t.Fatalf("expected 2 course sources, got %d: %+v", len(sources), sources)
	}
	if !strings.Contains(sources[0].Title, "Artificial Intelligence and Data Science") {
		t.Fatalf("expected course name in source title, got %q", sources[0].Title)
	}
	if !strings.Contains(sources[1].Title, "Computer Science and Business Systems") {
		t.Fatalf("expected course name in source title, got %q", sources[1].Title)
	}
}

func TestBuildOverview_SourcesDedupedAndCapped(t *testing.T) {
	rawURLs := make([]interface{}, 0, 20)
	for i := 0; i < 20; i++ {
		rawURLs = append(rawURLs, "https://kpriet.ac.in/page-"+strings.Repeat("a", i+1))
	}
	doc := map[string]interface{}{
		"college_name": "KPR Institute of Engineering and Technology",
		"overview": map[string]interface{}{
			"data_sources": rawURLs,
		},
	}
	_, _, sources := buildOverview(doc)
	if len(sources) > 12 {
		t.Fatalf("expected overview sources capped at 12, got %d", len(sources))
	}
	seen := map[string]bool{}
	for _, s := range sources {
		if seen[s.URL] {
			t.Fatalf("duplicate source URL %s", s.URL)
		}
		seen[s.URL] = true
	}
}
