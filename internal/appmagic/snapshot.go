package appmagic

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// idKeys name an item, tried in order: a creative's, update's, united app's
// or united publisher's own id, then the united app or publisher a record is
// about, then a store app or publisher.
var idKeys = []string{"id", "united_application_id", "united_publisher_id", "store_application_id", "storeApplicationId", "store_publisher_id"}

// Snapshot turns a response into a feed snapshot. A list, at the top or in
// the response's data, whose items each have a different id becomes a list
// of items: each keeps AppMagic's fields, and gains a string id and its
// 1-based rank in the response, so feed.<name>#<id> selects one. Any other
// response, such as a series with a row per date, is the snapshot as is.
func Snapshot(body []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()

	var data any
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("the response is not JSON: %w", err)
	}

	list, ok := findList(data)
	if !ok || len(list) == 0 {
		return data, nil
	}

	items := make([]map[string]any, 0, len(list))
	seen := map[string]bool{}
	for i, entry := range list {
		obj, ok := entry.(map[string]any)
		if !ok {
			return data, nil
		}
		id, ok := itemID(obj)
		if !ok || seen[id] {
			return data, nil
		}
		seen[id] = true

		item := make(map[string]any, len(obj)+2)
		for key, value := range obj {
			item[key] = value
		}
		item["id"] = id
		if _, has := obj["rank"]; !has {
			item["rank"] = json.Number(fmt.Sprint(i + 1))
		}
		items = append(items, item)
	}

	return items, nil
}

func findList(data any) ([]any, bool) {
	if list, ok := data.([]any); ok {
		return list, true
	}
	if obj, ok := data.(map[string]any); ok && len(obj) == 1 {
		if list, ok := obj["data"].([]any); ok {
			return list, true
		}
	}

	return nil, false
}

// itemID is an item's own id, or that of the app it holds, as a trending or
// similar app does.
func itemID(v map[string]any) (string, bool) {
	for _, key := range idKeys {
		switch id := v[key].(type) {
		case string:
			if id != "" {
				return id, true
			}
		case json.Number:
			return id.String(), true
		}
	}
	if app, ok := v["application"].(map[string]any); ok {
		return itemID(app)
	}

	return "", false
}
