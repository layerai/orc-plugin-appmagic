package appmagic_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/layerai/orc-plugin-appmagic/internal/appmagic"
)

var now = time.Date(2026, 12, 17, 23, 30, 0, 0, time.FixedZone("PST", -8*3600)) // 2026-12-18 in UTC

func TestRequestURL(t *testing.T) {
	cases := map[string]struct {
		source, want string
	}{
		"top chart": {
			"appmagic://tops/applications?store=2&country=US&sort=top_grossing&date=2026-12-07&limit=25",
			"https://api.appmagic.rocks/v1/tops/applications?country=US&date=2026-12-07&limit=25&sort=top_grossing&store=2",
		},
		"relative dates": {
			"appmagic://tops/trending?store=4&type=top_free&country=WW&date_from=4w&date_to=yesterday",
			"https://api.appmagic.rocks/v1/tops/trending?country=WW&date_from=2026-11-20&date_to=2026-12-17&store=4&type=top_free",
		},
		"camel case dates and repeated parameters": {
			"appmagic://adint/application-ads?appIds=com.example.game&appIds=123&country=US&dateFrom=7d&dateTo=today&sort=score&aggregation=week",
			"https://api.appmagic.rocks/v1/adint/application-ads?aggregation=week&appIds=com.example.game&appIds=123&country=US&dateFrom=2026-12-11&dateTo=2026-12-18&sort=score",
		},
		"one segment":    {"appmagic://featuring?store=2&country=US", "https://api.appmagic.rocks/v1/featuring?country=US&store=2"},
		"path in a path": {"appmagic://applications/2/123456/screenshots/", "https://api.appmagic.rocks/v1/applications/2/123456/screenshots"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := appmagic.RequestURL(appmagic.DefaultBaseURL, tc.source, now)
			if err != nil || got != tc.want {
				t.Errorf("RequestURL = %q, %v\nwant %q", got, err, tc.want)
			}
		})
	}

	if got, _ := appmagic.RequestURL("http://127.0.0.1:8080/am/", "appmagic://tags", now); got != "http://127.0.0.1:8080/am/v1/tags" {
		t.Errorf("with a base URL path: %q", got)
	}
}

func TestRequestURLRefusals(t *testing.T) {
	cases := map[string]struct {
		source, problem string
	}{
		"other scheme":     {"layer://trends", "is not an appmagic:// source"},
		"no endpoint":      {"appmagic://", "must be appmagic://<endpoint>"},
		"login in source":  {"appmagic://me:hunter2@tops/applications", "set the appmagic credential"},
		"bad date":         {"appmagic://tops/applications?date=last+week", "date: must be a date"},
		"bad camel date":   {"appmagic://adint/stats?dateTo=2026-13-01", "dateTo: must be a date"},
		"port in endpoint": {"appmagic://tops:80/applications", "must be appmagic://<endpoint>"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := appmagic.RequestURL(appmagic.DefaultBaseURL, tc.source, now)
			var sourceErr *appmagic.SourceError
			if !errors.As(err, &sourceErr) || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("err = %v, want %q", err, tc.problem)
			}
		})
	}

	// The password never appears in the error that refuses it.
	_, err := appmagic.RequestURL(appmagic.DefaultBaseURL, "appmagic://me:hunter2@tops/applications", now)
	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("the error repeats the password: %v", err)
	}
}

func TestSnapshot(t *testing.T) {
	cases := map[string]struct {
		body, want string
	}{
		"top chart": {
			`[{"place":1,"store":2,"store_application_id":"553834731","value":900},{"place":2,"store":2,"store_application_id":"1094591345","value":700}]`,
			`[{"id":"553834731","place":1,"rank":1,"store":2,"store_application_id":"553834731","value":900},{"id":"1094591345","place":2,"rank":2,"store":2,"store_application_id":"1094591345","value":700}]`,
		},
		"united top": {
			`[{"place":1,"united_application_id":42,"value":5}]`,
			`[{"id":"42","place":1,"rank":1,"united_application_id":42,"value":5}]`,
		},
		"creatives keep their own id": {
			`[{"id":"c80cd228","storeApplicationId":"com.example","videoUrl":"https://cdn/x.mp4"}]`,
			`[{"id":"c80cd228","rank":1,"storeApplicationId":"com.example","videoUrl":"https://cdn/x.mp4"}]`,
		},
		"an app inside the item": {
			`[{"application":{"id":7,"name":"Game"},"screenshots":[]}]`,
			`[{"application":{"id":7,"name":"Game"},"id":"7","rank":1,"screenshots":[]}]`,
		},
		"a list in data": {
			`{"data":[{"id":1},{"id":2}]}`,
			`[{"id":"1","rank":1},{"id":"2","rank":2}]`,
		},
		"a series is kept as it is": {
			`[{"date":"2026-12-01","store_application_id":"1","downloads":5},{"date":"2026-12-02","store_application_id":"1","downloads":6}]`,
			`[{"date":"2026-12-01","downloads":5,"store_application_id":"1"},{"date":"2026-12-02","downloads":6,"store_application_id":"1"}]`,
		},
		"rows with no id are kept as they are": {`[{"country":"US","value":1}]`, `[{"country":"US","value":1}]`},
		"an object":                            {`{"adSources":[],"networks":[{"network":"applovin"}]}`, `{"adSources":[],"networks":[{"network":"applovin"}]}`},
		"empty list":                           {`[]`, `[]`},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := appmagic.Snapshot([]byte(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(got)
			if string(data) != tc.want {
				t.Errorf("snapshot = %s\nwant      %s", data, tc.want)
			}
		})
	}

	if _, err := appmagic.Snapshot([]byte("<html>")); err == nil {
		t.Error("a body that is not JSON was accepted")
	}
}

func TestCheckResponse(t *testing.T) {
	if err := appmagic.CheckResponse(200, []byte(`[]`)); err != nil {
		t.Errorf("200 = %v", err)
	}

	err := appmagic.CheckResponse(422, []byte(`{"code":602,"message":"date: Minimum date is 2015-01-01"}`))
	var apiErr *appmagic.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 422 || err.Error() != "AppMagic returned 422: date: Minimum date is 2015-01-01" {
		t.Errorf("422 = %v", err)
	}

	if err := appmagic.CheckResponse(502, []byte("<html>bad gateway</html>")); err == nil || err.Error() != "AppMagic returned 502" {
		t.Errorf("502 = %v", err)
	}
}
