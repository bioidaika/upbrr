// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/cookies"
	"github.com/autobrr/upbrr/internal/httpclient"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/internal/trackers/impl/commonhttp"
	"github.com/autobrr/upbrr/pkg/api"
)

const (
	authResponseMaxBytes = 1 << 20
	authUploadPath       = "/upload.php"

	announceMissingMessage     = "announce_url with a passkey query parameter is required in addition to imported cookies"
	announceInvalidMessage     = "announce_url must be a valid HTTP(S) URL with a passkey query parameter"
	announcePasskeyMessage     = "announce_url must contain a non-empty passkey query parameter"
	announcePlaceholderMessage = "announce_url must replace the placeholder passkey with a personal passkey"
)

func resolveAuthConfigBlocker(_ config.Config, cfg config.TrackerConfig) string {
	return announceURLBlocker(cfg.AnnounceURL)
}

func resolveAuthSessionForTrackerAuth(
	ctx context.Context,
	cfg config.TrackerConfig,
	dbPath string,
	_ api.TrackerAuthLoginRequest,
) error {
	return resolveAuthSessionAt(ctx, cfg, dbPath, defaultBaseURL, nil)
}

func resolveAuthSessionAt(
	ctx context.Context,
	cfg config.TrackerConfig,
	dbPath string,
	baseURL string,
	httpClient *http.Client,
) error {
	if blocker := announceURLBlocker(cfg.AnnounceURL); blocker != "" {
		return &trackers.AuthResolutionError{
			Reason:       blocker,
			AuthRequired: true,
			Err:          errors.New("trackers: NETHD personal announce URL is invalid or missing"),
		}
	}
	values, err := loadCookies(ctx, dbPath, baseURL)
	if err != nil || len(values) == 0 {
		if err == nil {
			err = cookies.ErrTrackerCookiesNotFound
		}
		return &trackers.AuthResolutionError{
			Reason:       "cookies missing",
			AuthRequired: true,
			Err:          fmt.Errorf("trackers: NETHD cookies unavailable: %w", err),
		}
	}
	return validateAuthCookies(ctx, baseURL, values, httpClient)
}

func validateAuthCookies(
	ctx context.Context,
	baseURL string,
	values []*http.Cookie,
	httpClient *http.Client,
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+authUploadPath, nil)
	if err != nil {
		return fmt.Errorf("trackers: NETHD session validation request build: %w", err)
	}
	req.Header.Set("User-Agent", "upbrr")
	commonhttp.ApplyCookies(req, values)

	client := httpclient.CloneWithTimeout(httpClient, httpclient.DefaultTimeout)
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return &trackers.AuthResolutionError{
			Reason:    "remote validation unavailable",
			Transient: true,
			Err:       fmt.Errorf("trackers: NETHD session validation request: %w", err),
		}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, authResponseMaxBytes+1))
	if err != nil {
		return &trackers.AuthResolutionError{
			Reason:    "remote validation unavailable",
			Transient: true,
			Err:       fmt.Errorf("trackers: NETHD read validation response: %w", err),
		}
	}
	if len(body) > authResponseMaxBytes {
		return &trackers.AuthResolutionError{
			Reason:    "remote validation unavailable",
			Transient: true,
			Err:       errors.New("trackers: NETHD validation response exceeds limit"),
		}
	}
	location := strings.ToLower(resp.Header.Get("Location"))
	loginRedirect := resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest && strings.Contains(location, "login")
	if resp.StatusCode >= http.StatusInternalServerError {
		return &trackers.AuthResolutionError{
			Reason:    "remote validation failed",
			Transient: true,
			Err:       fmt.Errorf("trackers: NETHD session validation failed status=%d", resp.StatusCode),
		}
	}
	if resp.StatusCode == http.StatusUnauthorized || loginRedirect {
		return confirmedInvalidAuthError(resp.StatusCode, "login response returned")
	}
	bodyText := string(body)
	loggedOut := looksLoggedOut(bodyText)
	if resp.StatusCode == http.StatusForbidden {
		if loggedOut || strings.Contains(location, "login") {
			return confirmedInvalidAuthError(resp.StatusCode, "login response returned")
		}
		return &trackers.AuthResolutionError{
			Reason:    "remote validation failed",
			Transient: true,
			Err:       fmt.Errorf("trackers: NETHD session validation failed status=%d", resp.StatusCode),
		}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &trackers.AuthResolutionError{
			Reason:    "remote validation failed",
			Transient: true,
			Err:       fmt.Errorf("trackers: NETHD session validation failed status=%d", resp.StatusCode),
		}
	}
	if loggedOut {
		return confirmedInvalidAuthError(resp.StatusCode, "login page returned")
	}
	if !looksLoggedIn(bodyText) {
		return &trackers.AuthResolutionError{
			Reason:    "remote validation failed",
			Transient: true,
			Err:       errors.New("trackers: NETHD logout marker not found"),
		}
	}
	return nil
}

func confirmedInvalidAuthError(status int, detail string) error {
	return &trackers.AuthResolutionError{
		Reason:           "stored session expired",
		ConfirmedInvalid: true,
		Err:              fmt.Errorf("trackers: NETHD session validation failed status=%d: %s", status, detail),
	}
}

func loadCookies(ctx context.Context, dbPath string, baseURL string) ([]*http.Cookie, error) {
	host := "nethd.org"
	if parsed, err := url.Parse(strings.TrimSpace(baseURL)); err == nil && parsed.Hostname() != "" {
		host = parsed.Hostname()
	}
	values, err := cookies.LoadTrackerHTTPCookies(ctx, dbPath, trackerName, host)
	if err != nil {
		return values, fmt.Errorf("trackers: NETHD load cookies: %w", err)
	}
	return values, nil
}

func cloneCookies(values []*http.Cookie) []*http.Cookie {
	cloned := make([]*http.Cookie, 0, len(values))
	for _, value := range values {
		if value == nil {
			continue
		}
		copy := *value
		cloned = append(cloned, &copy)
	}
	return cloned
}

func announceURLBlocker(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return announceMissingMessage
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil ||
		(!strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https")) {
		return announceInvalidMessage
	}
	foundPasskey := false
	for key, values := range parsed.Query() {
		if !strings.EqualFold(strings.TrimSpace(key), "passkey") {
			continue
		}
		foundPasskey = true
		if len(values) == 0 {
			return announcePasskeyMessage
		}
		for _, value := range values {
			passkey := strings.TrimSpace(value)
			if passkey == "" {
				return announcePasskeyMessage
			}
			if passkeyIsPlaceholder(passkey) {
				return announcePlaceholderMessage
			}
		}
	}
	if !foundPasskey {
		return announcePasskeyMessage
	}
	return ""
}

func validateAnnounceURL(rawURL string) error {
	if blocker := announceURLBlocker(rawURL); blocker != "" {
		return errors.New(blocker)
	}
	return nil
}

func passkeyIsPlaceholder(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	normalized = strings.Trim(normalized, "<>[]{}()")
	normalized = strings.NewReplacer("-", "_", " ", "_").Replace(normalized)
	return normalized == "PASSKEY" || normalized == "YOUR_PASSKEY"
}

func looksLoggedIn(body string) bool {
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokenizer.Next() { //nolint:exhaustive // Only HTML tokens relevant to link discovery are handled.
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			if !strings.EqualFold(token.Data, "a") {
				continue
			}
			for _, attr := range token.Attr {
				if !strings.EqualFold(attr.Key, "href") {
					continue
				}
				candidate, err := url.Parse(strings.TrimSpace(attr.Val))
				if err == nil && strings.EqualFold(strings.TrimPrefix(candidate.Path, "/"), "logout.php") {
					return true
				}
			}
		case html.TextToken, html.EndTagToken, html.CommentToken, html.DoctypeToken:
			continue
		}
	}
}

func looksLoggedOut(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "takelogin.php") ||
		strings.Contains(lower, `name="username"`) ||
		strings.Contains(lower, `name='username'`) ||
		strings.Contains(lower, `name="password"`) ||
		strings.Contains(lower, `name='password'`)
}
