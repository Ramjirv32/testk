package studentsvc

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// userLocks serializes per-user read-check-write sequences (quota check +
// insert). The backend is a single instance; lock entries are created lazily
// and the map stays tiny because only actively submitting users appear in it.
var userLocks sync.Map // userID -> *sync.Mutex

func lockUser(userID string) func() {
	value, _ := userLocks.LoadOrStore(userID, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func regexpQuote(s string) string { return regexp.QuoteMeta(s) }

// newID returns a fresh 24-char hex id.
func newID() string { return primitive.NewObjectID().Hex() }

// idString renders either a string id or a BSON ObjectID as a hex string.
func idString(v interface{}) string {
	switch id := v.(type) {
	case string:
		return id
	case primitive.ObjectID:
		return id.Hex()
	case nil:
		return ""
	default:
		return ""
	}
}

// num converts the loose numeric values found in scraped college documents
// (int, int32, int64, float64, json numbers, numeric strings) into an int.
func num(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(math.Round(n))
	case float32:
		return int(math.Round(float64(n)))
	case string:
		s := strings.TrimSpace(strings.ReplaceAll(n, ",", ""))
		if s == "" {
			return 0
		}
		f, err := strconv.ParseFloat(strings.TrimLeft(s, "#"), 64)
		if err != nil {
			return 0
		}
		return int(math.Round(f))
	default:
		return 0
	}
}

// nested walks a decoded BSON document by dotted path.
func nested(doc map[string]interface{}, path string) interface{} {
	var cur interface{} = doc
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil
		}
		cur, ok = m[part]
		if !ok {
			return nil
		}
	}
	return cur
}

func nestedInt(doc map[string]interface{}, paths ...string) int {
	for _, p := range paths {
		if v := nested(doc, p); v != nil {
			if n := num(v); n != 0 {
				return n
			}
		}
	}
	return 0
}

func str(v interface{}) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// stringSlice flattens the shapes a text field can take in a decoded BSON
// document: []string, []interface{}, bson.A or a single string.
func stringSlice(v interface{}) []string {
	switch list := v.(type) {
	case []string:
		return list
	case primitive.A: // the driver decodes BSON arrays into this named type
		return stringSliceAny(list)
	case []interface{}:
		return stringSliceAny(list)
	case string:
		if strings.TrimSpace(list) == "" {
			return nil
		}
		return []string{list}
	}
	return nil
}

func stringSliceAny(list []interface{}) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s := str(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// mapSlice normalises a decoded array of documents. BSON arrays arrive as
// primitive.A, which a plain []interface{} type switch does NOT match — that
// silent mismatch is why structured requirements were never read.
func mapSlice(v interface{}) []map[string]interface{} {
	var rows []interface{}
	switch list := v.(type) {
	case primitive.A:
		rows = list
	case []interface{}:
		rows = list
	default:
		return nil
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		if m, ok := row.(map[string]interface{}); ok {
			out = append(out, m)
		}
	}
	return out
}

// rankFromValue extracts the first number from a ranking string such as
// "#32 (QS Global MBA Ranking 2026)" or "=151-200".
func rankFromValue(v interface{}) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, n > 0
	case int32:
		return int(n), n > 0
	case int64:
		return int(n), n > 0
	case float64:
		return int(n), n > 0
	case string:
		m := regexp.MustCompile(`\d+`).FindString(n)
		if m == "" {
			return 0, false
		}
		i, err := strconv.Atoi(m)
		if err != nil || i <= 0 {
			return 0, false
		}
		return i, true
	}
	return 0, false
}

// displayRank shortens a verbose ranking string to its "#N" headline when it
// has one, otherwise returns the original text.
func displayRank(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		if m := regexp.MustCompile(`#\d+`).FindString(s); m != "" {
			return m
		}
		if r, ok := rankFromValue(s); ok {
			return fmt.Sprintf("#%d", r)
		}
		return s
	}
	if r, ok := rankFromValue(v); ok {
		return fmt.Sprintf("#%d", r)
	}
	return nil
}
