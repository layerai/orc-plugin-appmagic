// Package appmagic turns feed sources into AppMagic API requests and their
// responses into feed snapshots. It holds no I/O, so it runs and is tested
// outside WebAssembly.
package appmagic

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Scheme is the URI scheme the plugin resolves.
const Scheme = "appmagic://"

// DefaultBaseURL is AppMagic's API.
const DefaultBaseURL = "https://api.appmagic.rocks"

// dateParams are the parameters whose values may be relative dates, as
// AppMagic's endpoints name them.
var dateParams = []string{"date", "date_from", "date_to", "dateFrom", "dateTo", "createdDateFrom", "createdDateTo"}

// SourceError is a source the plugin cannot map to a request.
type SourceError struct{ Msg string }

func (e *SourceError) Error() string { return e.Msg }

func sourceErrorf(format string, args ...any) error {
	return &SourceError{Msg: fmt.Sprintf(format, args...)}
}

// RequestURL maps a source to the API request that resolves it:
//
//	appmagic://tops/applications?store=2&country=US&sort=top_grossing&date=7d
//	GET {base}/v1/tops/applications?country=US&date=2026-12-10&sort=top_grossing&store=2
//
// The path and the parameters pass through as AppMagic documents them; a
// repeated parameter (tag_ids=1&tag_ids=2) stays repeated. Relative dates
// resolve against now, in UTC.
func RequestURL(baseURL, source string, now time.Time) (string, error) {
	rest, ok := strings.CutPrefix(source, Scheme)
	if !ok {
		return "", sourceErrorf("%s is not an %s source", Redact(source), Scheme)
	}
	shown := Redact(source)

	u, err := url.Parse("x://" + rest)
	if err != nil {
		return "", sourceErrorf("%s: %v", shown, err)
	}
	if u.User != nil {
		return "", sourceErrorf("%s holds a login: remove it, and set the appmagic credential instead (ORC_CREDENTIAL_APPMAGIC), so it stays out of the project and orc.lock", shown)
	}
	if u.Host == "" || u.Port() != "" || u.Fragment != "" {
		return "", sourceErrorf("%s must be %s<endpoint>?<parameters>, such as %stops/applications?store=2&country=US&sort=top_grossing&date=yesterday", shown, Scheme, Scheme)
	}
	path := u.Host
	if p := strings.Trim(u.Path, "/"); p != "" {
		path += "/" + p
	}

	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", sourceErrorf("%s: %v", shown, err)
	}

	for _, name := range dateParams {
		values := query[name]
		for i, value := range values {
			date, err := ResolveDate(value, now)
			if err != nil {
				return "", sourceErrorf("%s: %s: %v", shown, name, err)
			}
			values[i] = date
		}
	}

	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" {
		return "", sourceErrorf("base URL %q is not a URL", baseURL)
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/v1/" + path
	base.RawQuery = query.Encode()

	return base.String(), nil
}

var login = regexp.MustCompile(`^(` + regexp.QuoteMeta(Scheme) + `)[^/@?#]*@`)

// Redact hides a login pasted into a source, for showing the source in an
// error.
func Redact(source string) string {
	return login.ReplaceAllString(source, "${1}REDACTED@")
}

var relative = regexp.MustCompile(`^(\d+)([dw])$`)

// ResolveDate returns a date parameter as YYYY-MM-DD: an absolute date as is,
// or today, yesterday, Nd (N days ago) or Nw (N weeks ago), in UTC.
func ResolveDate(value string, now time.Time) (string, error) {
	today := now.UTC()

	switch value {
	case "today":
		return today.Format(time.DateOnly), nil
	case "yesterday":
		return today.AddDate(0, 0, -1).Format(time.DateOnly), nil
	}

	if m := relative.FindStringSubmatch(value); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return "", err
		}
		if m[2] == "w" {
			n *= 7
		}
		return today.AddDate(0, 0, -n).Format(time.DateOnly), nil
	}

	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return "", errors.New("must be a date (2026-12-01), today, yesterday, or a number of days or weeks ago (7d, 4w)")
	}

	return value, nil
}
