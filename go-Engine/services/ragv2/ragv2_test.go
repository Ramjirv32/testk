package ragv2

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestExtractSections_ApprovedOnly(t *testing.T) {
	oid := primitive.NewObjectID()
	for _, status := range []string{"pending", "rejected", "", "draft", "unapproved"} {
		doc := bson.M{
			"_id":             oid,
			"college_name":    "NonApproved University",
			"approval_status": status,
			"about":           "Should never be emitted",
		}
		if got := ExtractSections(doc, "mxbai-embed-large"); len(got) != 0 {
			t.Fatalf("expected 0 sections for status %q, got %d", status, len(got))
		}
	}
	if got := ExtractSections(nil, "mxbai-embed-large"); len(got) != 0 {
		t.Fatalf("expected 0 sections for nil doc, got %d", len(got))
	}

	approvedDoc := bson.M{
		"_id":             oid,
		"college_name":    "PSG College of Technology",
		"slug":            "psg-college-of-technology",
		"country":         "India",
		"city":            "Coimbatore",
		"approval_status": "approved",
		"about":           "Premier engineering institution.",
		"fees":            bson.M{"tuition": "INR 2,50,000"},
	}
	secs := ExtractSections(approvedDoc, "mxbai-embed-large")
	if len(secs) != len(PublicSections) {
		t.Fatalf("expected %d sections, got %d", len(PublicSections), len(secs))
	}
	for _, s := range secs {
		if s.ApprovalStatus != "approved" {
			t.Fatalf("expected approved status, got %q", s.ApprovalStatus)
		}
		if s.CollegeID != oid.Hex() {
			t.Fatalf("expected college_id %s, got %s", oid.Hex(), s.CollegeID)
		}
	}
}

func TestExtractSections_UniformBSONTypes(t *testing.T) {
	oid := primitive.NewObjectID()
	docD := primitive.D{
		{Key: "_id", Value: oid},
		{Key: "college_name", Value: "Test Institute"},
		{Key: "country", Value: "India"},
		{Key: "city", Value: "Chennai"},
		{Key: "approval_status", Value: " Approved "},
		{Key: "fees", Value: primitive.D{
			{Key: "UG", Value: map[string]interface{}{"per_year": 150000}},
			{Key: "_internal", Value: "hidden"},
		}},
		{Key: "scholarships", Value: primitive.A{
			primitive.D{{Key: "name", Value: "Merit Award"}},
			bson.M{"name": "Need Grant"},
		}},
	}
	secs := ExtractSectionsAny(docD, "mxbai-embed-large")
	if len(secs) != len(PublicSections) {
		t.Fatalf("expected %d sections from primitive.D, got %d", len(PublicSections), len(secs))
	}
	var feesText, scholText string
	for _, s := range secs {
		if s.Section == "fees" {
			feesText = s.Text
		}
		if s.Section == "scholarships" {
			scholText = s.Text
		}
	}
	if !strings.Contains(feesText, "150000") || strings.Contains(feesText, "hidden") {
		t.Fatalf("unexpected fees text: %q", feesText)
	}
	if !strings.Contains(scholText, "Merit Award") || !strings.Contains(scholText, "Need Grant") {
		t.Fatalf("unexpected scholarships text: %q", scholText)
	}
}

type mockSectionWriter struct {
	upserted []SectionPayload
	deleted  []string
	delErr   error
}

func (m *mockSectionWriter) UpsertSectionPoints(_ context.Context, _ string, items []SectionPayload, _ [][]float32) error {
	m.upserted = append(m.upserted, items...)
	return nil
}

func (m *mockSectionWriter) DeleteByCollegeID(_ context.Context, _ string, collegeID string) error {
	if m.delErr != nil {
		return m.delErr
	}
	m.deleted = append(m.deleted, collegeID)
	return nil
}

type mockEmbedder struct {
	model string
	err   error
}

func (m *mockEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	if m.err != nil {
		return nil, m.err
	}
	return []float32{0.1, 0.2}, nil
}

func (m *mockEmbedder) modelName() string { return m.model }

func TestIndexCollege_DeletesWhenUnapproved(t *testing.T) {
	oid := primitive.NewObjectID()
	w := &mockSectionWriter{}
	n, err := indexCollegeWith(context.Background(), w, nil, "col_v2", bson.M{
		"_id":             oid,
		"college_name":    "Unapproved College",
		"approval_status": "pending",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 indexed points, got %d", n)
	}
	if len(w.deleted) != 1 || w.deleted[0] != oid.Hex() {
		t.Fatalf("expected DeleteByCollegeID(%s), got %v", oid.Hex(), w.deleted)
	}
	if len(w.upserted) != 0 {
		t.Fatalf("expected 0 upserted points, got %d", len(w.upserted))
	}
}

func TestBuildApprovedSearchFilter_AlwaysEnforcesApproved(t *testing.T) {
	for _, tc := range []struct {
		country string
		section string
		wantLen int
	}{
		{"", "", 1},
		{"India", "", 2},
		{"", "fees", 2},
		{"India", "fees", 3},
	} {
		f := buildApprovedSearchFilter(SearchFilterOpts{Country: tc.country, Section: tc.section})
		if len(f.Must) != tc.wantLen {
			t.Fatalf("(%q,%q) Must len = %d, want %d", tc.country, tc.section, len(f.Must), tc.wantLen)
		}
		fm := f.Must[0].GetField()
		if fm == nil || fm.GetKey() != "approval_status" || fm.GetMatch().GetKeyword() != "approved" {
			t.Fatalf("first Must condition must enforce approval_status == approved, got %+v", f.Must[0])
		}
	}
}

type mockOutboxRepo struct {
	items   []OutboxItem
	docs    map[string]bson.M
	errs    map[string]error
	doneIDs []primitive.ObjectID
	failed  []string
}

func (m *mockOutboxRepo) FetchDueOutbox(_ context.Context, _ int64) ([]OutboxItem, error) {
	return m.items, nil
}

func (m *mockOutboxRepo) FetchCollegeByID(_ context.Context, id string) (bson.M, error) {
	if err, ok := m.errs[id]; ok {
		return nil, err
	}
	if doc, ok := m.docs[id]; ok {
		return doc, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (m *mockOutboxRepo) MarkOutboxDone(_ context.Context, id primitive.ObjectID) error {
	m.doneIDs = append(m.doneIDs, id)
	return nil
}

func (m *mockOutboxRepo) MarkOutboxFailed(_ context.Context, id primitive.ObjectID, _ int, errMsg string) error {
	m.failed = append(m.failed, id.Hex()+":"+errMsg)
	return nil
}

func TestProcessOutbox_TransientErrorDoesNotPrune(t *testing.T) {
	idMissing := primitive.NewObjectID()
	idTransient := primitive.NewObjectID()
	idDelete := primitive.NewObjectID()

	repo := &mockOutboxRepo{
		items: []OutboxItem{
			{ID: idMissing, CollegeID: "missing_id", Action: "upsert"},
			{ID: idTransient, CollegeID: "transient_id", Action: "upsert", Attempts: 1},
			{ID: idDelete, CollegeID: "deleted_id", Action: "delete"},
		},
		errs: map[string]error{
			"missing_id":   mongo.ErrNoDocuments,
			"transient_id": errors.New("connection reset by peer"),
		},
	}
	w := &mockSectionWriter{}
	emb := &mockEmbedder{model: "mxbai-embed-large"}

	proc, fail, err := processOutboxWith(context.Background(), repo, w, emb, "col_v2", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if proc != 2 || fail != 1 {
		t.Fatalf("expected processed=2 failed=1, got processed=%d failed=%d", proc, fail)
	}
	// Only missing_id and deleted_id should be deleted; transient_id must NOT be pruned.
	if len(w.deleted) != 2 || w.deleted[0] != "missing_id" || w.deleted[1] != "deleted_id" {
		t.Fatalf("unexpected deleted IDs: %v", w.deleted)
	}
	if len(repo.failed) != 1 || !strings.Contains(repo.failed[0], "connection reset") {
		t.Fatalf("expected transient failure recorded, got %v", repo.failed)
	}
}

func TestStablePointUUID_Deterministic(t *testing.T) {
	a := StablePointUUID("abc", "overview", 0)
	b := StablePointUUID("abc", "overview", 0)
	c := StablePointUUID("abc", "fees", 0)
	if a != b {
		t.Fatalf("expected deterministic UUID, got %s vs %s", a, b)
	}
	if a == c {
		t.Fatalf("expected distinct UUIDs for different sections")
	}
	if len(a) != 36 {
		t.Fatalf("expected UUID length 36, got %d (%s)", len(a), a)
	}
}
