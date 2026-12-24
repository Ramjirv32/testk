package utils

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// JSONSafe converts a decoded Mongo value (struct or map) into plain
// map[string]interface{} trees. The driver decodes documents nested inside
// interface{} fields as bson.D, which json.Marshal renders as
// [{"Key":"year","Value":2027}] — useless to the frontend. This normalises the
// whole tree once, at the response/cache boundary.
func JSONSafe(v interface{}) interface{} {
	raw, err := bson.Marshal(v)
	if err != nil {
		return v
	}
	var m bson.M
	if err := bson.Unmarshal(raw, &m); err != nil {
		return v
	}
	return normalizeJSONValue(m)
}

func normalizeJSONValue(v interface{}) interface{} {
	switch x := v.(type) {
	case bson.M:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[k] = normalizeJSONValue(val)
		}
		return out
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[k] = normalizeJSONValue(val)
		}
		return out
	case bson.D:
		out := make(map[string]interface{}, len(x))
		for _, e := range x {
			out[e.Key] = normalizeJSONValue(e.Value)
		}
		return out
	case primitive.A:
		out := make([]interface{}, len(x))
		for i, val := range x {
			out[i] = normalizeJSONValue(val)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, val := range x {
			out[i] = normalizeJSONValue(val)
		}
		return out
	default:
		return v
	}
}
