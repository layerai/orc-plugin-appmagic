//go:build wasip1

// Command orc-plugin-appmagic is the ORC feed plugin for AppMagic. It resolves
// appmagic:// sources with AppMagic's API, sending every request through orc,
// which enforces the hosts and adds the login the user approved as a Basic
// Authorization header.
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o plugin.wasm .
package main

import (
	"errors"
	"strconv"
	"time"

	"github.com/layerai/orc/sdk"

	"github.com/layerai/orc-plugin-appmagic/internal/appmagic"
)

// Version is this plugin's version.
const Version = "0.1.0" // x-release-please-version

// hosts are the hosts the plugin calls. testHosts adds a local server for
// tests.
var hosts = append([]string{"api.appmagic.rocks"}, testHosts...)

func init() {
	sdk.Register(sdk.Plugin{
		Description: sdk.Description{
			Name:    "appmagic",
			Version: Version,
			Types:   []string{"feed"},
			Feed:    &sdk.FeedInfo{Schemes: []string{appmagic.Scheme}},
			Permissions: sdk.Permissions{
				Hosts: hosts,
				Credentials: []sdk.Credential{{
					Name:        "appmagic",
					Description: "An AppMagic API login, base64(login:password)",
					Header:      "Authorization",
					Prefix:      "Basic ",
				}},
			},
			Config: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"base_url": map[string]any{"type": "string", "description": "Another AppMagic API, instead of " + appmagic.DefaultBaseURL},
				},
			},
		},
		Feed: feed{},
	})
}

func main() {}

type feed struct{}

func (feed) Resolve(req sdk.FeedRequest) (any, error) {
	base := appmagic.DefaultBaseURL
	if v, ok := sdk.Config("base_url"); ok && v != "" {
		base = v
	}

	url, err := appmagic.RequestURL(base, req.Source, time.Now())
	if err != nil {
		return nil, sdk.Errorf(sdk.CodeInvalidInput, "%v", err)
	}

	resp, err := sdk.HTTP(sdk.HTTPRequest{
		Method:     "GET",
		URL:        url,
		Headers:    map[string]string{"Accept": "application/json", "User-Agent": "orc-plugin-appmagic/" + Version},
		Credential: "appmagic",
	})
	if err != nil {
		return nil, err
	}

	if err := appmagic.CheckResponse(resp.Status, resp.Body); err != nil {
		return nil, protocolError(resp, err)
	}

	snapshot, err := appmagic.Snapshot(resp.Body)
	if err != nil {
		return nil, sdk.Errorf(sdk.CodeRejected, "%v", err)
	}

	return snapshot, nil
}

// protocolError gives an API error orc's code for it, so orc retries what
// can succeed later and reports the rest. orc names the feed.
func protocolError(resp *sdk.HTTPResponse, err error) error {
	e := sdk.Errorf(sdk.CodeUnavailable, "%v", err)

	var apiErr *appmagic.APIError
	if !errors.As(err, &apiErr) {
		return e
	}

	switch status := apiErr.Status; {
	case status == 401:
		e.Code = sdk.CodeUnauthorized
		e.Message += ": check the login in ORC_CREDENTIAL_APPMAGIC, base64(login:password)"
	case status == 403:
		e.Code = sdk.CodeForbidden
		e.Message += ": the account's plan or limits may not include this endpoint"
	case status == 404:
		e.Code = sdk.CodeNotFound
	case status == 400 || status == 422:
		e.Code = sdk.CodeRejected
	case status == 429:
		e.Code, e.Retryable = sdk.CodeRateLimited, true
		if seconds, err := strconv.Atoi(resp.Headers["retry-after"]); err == nil && seconds > 0 {
			e.RetryAfterMS = seconds * 1000
		}
	case status >= 500:
		e.Retryable = true
	}

	return e
}
