package assessmentsvc

import "testing"

func TestValidateMBTICoverage(t *testing.T) {
	key := mbtiScoringKey()
	if err := validateMBTICoverage(nil, key); err == nil {
		t.Fatalf("empty MBTI submission must be rejected")
	}
	partial := []int{1, 15, 29, 43}
	if err := validateMBTICoverage(partial, key); err == nil {
		t.Fatalf("a 4/70 submission must be rejected")
	}
	all := make([]int, 0, len(key))
	for id := range key {
		all = append(all, id)
	}
	if err := validateMBTICoverage(all, key); err != nil {
		t.Fatalf("70/70 should pass: %v", err)
	}
}
