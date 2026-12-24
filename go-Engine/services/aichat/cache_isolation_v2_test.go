package aichat

import (
	"context"
	"testing"

	"gobackend/services/aiagent"
)

func TestCacheKeyIsolation_GuestDeviceAndStateFilters(t *testing.T) {
	ctx := context.Background()
	gidA := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	gidB := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	scopeA := aiagent.WorkspaceScope("", gidA)
	scopeB := aiagent.WorkspaceScope("", gidB)

	aiagent.SaveConversationState(ctx, aiagent.ConversationState{
		SessionID: "s-test-ug", UserScope: scopeA,
		ActiveCollegeSlug: "psg-college-of-technology", ActiveTopic: "programs",
		Filters: aiagent.ConversationFilters{Level: "UG"},
	})
	aiagent.SaveConversationState(ctx, aiagent.ConversationState{
		SessionID: "s-test-pg", UserScope: scopeA,
		ActiveCollegeSlug: "psg-college-of-technology", ActiveTopic: "programs",
		Filters: aiagent.ConversationFilters{Level: "PG"},
	})
	aiagent.SaveConversationState(ctx, aiagent.ConversationState{
		SessionID: "s-test-ug", UserScope: scopeB,
		ActiveCollegeSlug: "psg-college-of-technology", ActiveTopic: "programs",
		Filters: aiagent.ConversationFilters{Level: "UG"},
	})

	// Same message + collegeSlug sent by frontend, different active level (UG vs PG) -> keys must differ.
	reqUG := Request{Message: "just course name and link", SessionID: "s-test-ug", CollegeSlug: "psg-college-of-technology", GuestID: gidA}
	reqPG := Request{Message: "just course name and link", SessionID: "s-test-pg", CollegeSlug: "psg-college-of-technology", GuestID: gidA}
	kUG, okUG := normalizedAnswerKeyForUser(ctx, reqUG, "")
	kPG, okPG := normalizedAnswerKeyForUser(ctx, reqPG, "")
	if !okUG || !okPG || kUG == kPG {
		t.Fatalf("follow-up keys collided across UG/PG: kUG=%q kPG=%q", kUG, kPG)
	}

	// Two different guest cookies sharing a sessionId must never collide.
	reqOtherGuest := Request{Message: "just course name and link", SessionID: "s-test-ug", CollegeSlug: "psg-college-of-technology", GuestID: gidB}
	kOther, okOther := normalizedAnswerKeyForUser(ctx, reqOtherGuest, "")
	if !okOther || kOther == kUG {
		t.Fatalf("guest A and guest B shared a cache key: %q", kUG)
	}
}

func TestPersonalizedResponsesNeverCached(t *testing.T) {
	ctx := context.Background()
	if shouldCacheResponse(Response{Answer: "Your recommendations", Personalized: true}) {
		t.Fatal("personalized response must never be cached, even for logged-in users")
	}
	if !shouldCacheResponse(Response{Answer: "Public answer"}) {
		t.Fatal("public response should remain cacheable")
	}

	req := Request{Message: "which colleges fit my marks?"}
	if k, ok := normalizedAnswerKeyForUser(ctx, req, ""); ok || k != "" {
		t.Fatalf("guest personal-lookalike query must bypass cache, got %q", k)
	}
	kAlice, okAlice := normalizedAnswerKeyForUser(ctx, req, "alice")
	kBob, okBob := normalizedAnswerKeyForUser(ctx, req, "bob")
	if !okAlice || !okBob || kAlice == kBob {
		t.Fatalf("personal queries must be isolated per user: %q vs %q", kAlice, kBob)
	}
}

func TestResolvedProgramShapeSuffix(t *testing.T) {
	if got := resolvedProgramShapeSuffix(0, []string{"name", "link"}, false); got != "_link" {
		t.Fatalf("got %q want _link", got)
	}
	if got := resolvedProgramShapeSuffix(5, []string{"link", "name"}, false); got != "_l5_link" {
		t.Fatalf("got %q want _l5_link", got)
	}
	if got := normalizeColumnList([]string{"Course", "Course Link"}); len(got) != 2 || got[0] != "name" || got[1] != "link" {
		t.Fatalf("normalizeColumnList got %v", got)
	}
	if got := resolvedProgramShapeSuffix(0, []string{"name"}, true); got != "_names" {
		t.Fatalf("got %q want _names", got)
	}
}


func TestShouldCacheSuccessfulResponse_RequiresNilError(t *testing.T) {
	if shouldCacheSuccessfulResponse(Response{Answer: "partial text"}, context.DeadlineExceeded) {
		t.Fatal("a response with a non-nil error must never be cached")
	}
	if !shouldCacheSuccessfulResponse(Response{Answer: "public"}, nil) {
		t.Fatal("successful public response should be cacheable")
	}
}

func TestCacheKey_HandoffFirstTurnIncludesGuestState(t *testing.T) {
	ctx := context.Background()
	gid := "cccccccccccccccccccccccccccccccc"
	guestScope := aiagent.WorkspaceScope("", gid)
	userScope := aiagent.WorkspaceScope("handoff-user", gid)
	sid := "s-handoff-cache-key"
	aiagent.SaveConversationState(ctx, aiagent.ConversationState{
		SessionID:         sid,
		UserScope:         guestScope,
		ActiveCollegeSlug: "psg-college-of-technology",
		ActiveTopic:       "programs",
		Filters:           aiagent.ConversationFilters{Level: "UG", Columns: []string{"name", "link"}},
	})

	req := Request{
		Message:     "just course name and link",
		SessionID:   sid,
		CollegeSlug: "psg-college-of-technology",
		GuestID:     gid,
	}
	k1, ok1 := normalizedAnswerKeyForUser(ctx, req, "handoff-user")
	if !ok1 || k1 == "" {
		t.Fatalf("expected cacheable key, got ok=%v key=%q", ok1, k1)
	}
	// The handoff should have persisted guest state under the authenticated scope;
	// a second call must produce the identical key (no missing Level/Columns).
	k2, ok2 := normalizedAnswerKeyForUser(ctx, req, "handoff-user")
	if !ok2 || k1 != k2 {
		t.Fatalf("expected stable key after handoff, got %q vs %q", k1, k2)
	}
	st := aiagent.LoadConversationState(ctx, userScope, sid)
	if st.Filters.Level != "UG" || st.ActiveCollegeSlug != "psg-college-of-technology" {
		t.Fatalf("expected guest state migrated to user scope, got %+v", st)
	}
	// Compare with an unshaped session to confirm level/columns are part of the key.
	aiagent.SaveConversationState(ctx, aiagent.ConversationState{
		SessionID:         sid + "-shaped",
		UserScope:         guestScope,
		ActiveCollegeSlug: "psg-college-of-technology",
		ActiveTopic:       "programs",
		Filters:           aiagent.ConversationFilters{Level: "UG"},
	})
	reqPlain := req
	reqPlain.SessionID = sid + "-shaped"
	kPlain, okPlain := normalizedAnswerKeyForUser(ctx, reqPlain, "handoff-user")
	if !okPlain || kPlain == k1 {
		t.Fatalf("expected shaped vs unshaped follow-up keys to differ: %q vs %q", k1, kPlain)
	}
}
