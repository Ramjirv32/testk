package models

import (
	"encoding/json"
	"time"
)

// marshalWithNullTimes serialises v and replaces the named time fields with
// JSON null when they are zero. encoding/json ignores omitempty for time.Time
// (it implements Marshaler), which is why admin payloads used to leak
// "0001-01-01T00:00:00Z".
func marshalWithNullTimes(v interface{}, optional map[string]time.Time) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(optional) == 0 {
		return raw, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for key, value := range optional {
		if value.IsZero() {
			fields[key] = json.RawMessage("null")
		}
	}
	return json.Marshal(fields)
}
