// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"

	"github.com/autobrr/upbrr/internal/httpclient"
	"github.com/autobrr/upbrr/internal/metadata/metautil"
	"github.com/autobrr/upbrr/internal/providerid"
	"github.com/autobrr/upbrr/internal/trackers/dupe"
	"github.com/autobrr/upbrr/internal/trackers/impl/commonhttp"
	"github.com/autobrr/upbrr/pkg/api"
)

const dupeResponseMaxBytes = 4 << 20

var (
	seoNameFirstPattern = regexp.MustCompile(`(?i)(?:^|/)([^/?#]+)-torrent-(\d+)\.html$`)
	seoIDFirstPattern   = regexp.MustCompile(`(?i)(?:^|/)torrent-(\d+)(?:-([^/?#]+))?\.html$`)
	sizeTextPattern     = regexp.MustCompile(`(?i)\d+(?:\.\d+)?\s*[kmgt]i?b`)
)

type duplicateSearcher struct {
	dbPath  string
	http    *http.Client
	baseURL string
}

func newDuplicateAdapter(deps dupe.Dependencies) dupe.Adapter {
	return newDuplicateAdapterAt(deps, defaultBaseURL)
}

func newDuplicateAdapterAt(deps dupe.Dependencies, baseURL string) dupe.Adapter {
	return &duplicateSearcher{
		dbPath:  deps.DBPath(),
		http:    deps.HTTPClient(),
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
	}
}

func (s *duplicateSearcher) Search(ctx context.Context, meta api.DuplicateSubject) dupe.AdapterResult {
	if s.http == nil {
		return dupe.Failed(dupe.FailureInternal, "NETHD handler misconfigured: no HTTP client", nil)
	}
	var searchTerm string
	searchArea := "4"
	if meta.Identity.IMDBID > 0 {
		searchTerm = providerid.IMDb(meta.Identity.IMDBID).Prefixed()
	} else {
		searchTerm = dupe.ProjectedSearchName(meta)
		if meta.Projection == nil {
			searchTerm = metautil.FirstNonEmptyTrimmed(meta.Release.Title, meta.ReleaseName)
		}
		searchArea = "0"
	}
	if strings.TrimSpace(searchTerm) == "" {
		return dupe.NotRun(dupe.NotRunMissingMetadata, "missing IMDb ID or title for NETHD dupe search", nil)
	}
	trackerCookies, err := loadCookies(ctx, s.dbPath, s.baseURL)
	if err != nil || len(trackerCookies) == 0 {
		return dupe.NotRun(dupe.NotRunMissingCredentials, "missing valid NETHD cookies", nil)
	}
	params := url.Values{
		"incldead":    {"0"},
		"search":      {searchTerm},
		"search_area": {searchArea},
		"search_mode": {"0"},
	}
	endpoint, err := url.Parse(s.baseURL + "/torrents.php")
	if err != nil {
		return dupe.Failed(dupe.FailureInternal, "NETHD search endpoint is invalid", err)
	}
	endpoint.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return dupe.Failed(dupe.FailureRequest, "NETHD search failed", err)
	}
	req.Header.Set("User-Agent", "upbrr")
	commonhttp.ApplyCookies(req, trackerCookies)
	client := httpclient.CloneWithTimeout(s.http, httpclient.DefaultTimeout)
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return dupe.Failed(dupe.FailureRequest, "NETHD search failed", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return dupe.Failed(dupe.FailureAuthentication, "NETHD authentication failed", nil)
	}
	if resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest {
		if isLoginLocation(resp.Header.Get("Location")) {
			return dupe.Failed(dupe.FailureAuthentication, "NETHD authentication failed", nil)
		}
		return dupe.Failed(
			dupe.FailureResponseStatus,
			"NETHD search redirected unexpectedly",
			fmt.Errorf("NETHD search returned status %d", resp.StatusCode),
		)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return dupe.Failed(
			dupe.FailureResponseStatus,
			"NETHD search failed",
			fmt.Errorf("NETHD search returned status %d", resp.StatusCode),
		)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dupeResponseMaxBytes+1))
	if err != nil {
		return dupe.Failed(dupe.FailureResponseParse, "NETHD response read failed", err)
	}
	if len(body) > dupeResponseMaxBytes {
		return dupe.Failed(dupe.FailureResponseParse, "NETHD response exceeds limit", nil)
	}
	root, err := xhtml.Parse(bytes.NewReader(body))
	if err != nil {
		return dupe.Failed(dupe.FailureResponseParse, "NETHD response parse failed", err)
	}
	if looksLoggedOut(string(body)) || looksLikeLoginPage(root) {
		return dupe.Failed(dupe.FailureAuthentication, "NETHD authentication failed", nil)
	}
	tables := resultTables(root)
	if len(tables) == 0 {
		return dupe.Failed(dupe.FailureResponseParse, "NETHD result table missing", nil)
	}

	rows := make([]*xhtml.Node, 0)
	for _, table := range tables {
		rows = append(rows, commonhttp.FindNodes(table, func(node *xhtml.Node) bool {
			return node.Type == xhtml.ElementNode && node.Data == "tr"
		})...)
	}
	entries := make([]api.DupeEntry, 0, len(rows))
	for _, row := range rows {
		detail, found, detailErr := detailLink(s.baseURL, row)
		if detailErr != nil {
			return dupe.Failed(dupe.FailureResponseParse, "NETHD torrent row is malformed", detailErr)
		}
		if !found {
			continue
		}
		name := strings.TrimSpace(commonhttp.NodeText(detail.node))
		if title := strings.TrimSpace(commonhttp.Attr(detail.node, "title")); len(title) > len(name) {
			name = title
		}
		slugName := strings.TrimSpace(strings.ReplaceAll(detail.slug, "-", " "))
		if len(slugName) > len(name) || (detectResolution(slugName) != "" && detectResolution(name) == "") {
			name = slugName
		}
		if name == "" {
			return dupe.Failed(dupe.FailureResponseParse, "NETHD torrent row has no release name", nil)
		}
		entry := api.DupeEntry{
			ID:   detail.id,
			Name: name,
			Link: detail.url,
		}
		cells := commonhttp.FindNodes(row, func(node *xhtml.Node) bool {
			return node.Type == xhtml.ElementNode && node.Data == "td"
		})
		for _, cell := range cells {
			sizeText := sizeTextPattern.FindString(strings.TrimSpace(commonhttp.NodeText(cell)))
			if sizeText == "" {
				continue
			}
			if size, ok := commonhttp.ParseSizeBytes(sizeText); ok {
				entry.SizeKnown = true
				entry.SizeBytes = size
				entry.SizeText = sizeText
			}
			break
		}
		entries = append(entries, entry)
	}
	return dupe.Resolved(entries, nil)
}

type parsedDetailLink struct {
	node *xhtml.Node
	id   string
	slug string
	url  string
}

func detailLink(baseURL string, root *xhtml.Node) (parsedDetailLink, bool, error) {
	links := commonhttp.FindNodes(root, func(node *xhtml.Node) bool {
		return node.Type == xhtml.ElementNode && node.Data == "a"
	})
	for _, link := range links {
		href := commonhttp.Attr(link, "href")
		if !isDetailHrefCandidate(href) {
			continue
		}
		id, slug, detailURL, err := parseDetailHref(baseURL, href)
		if err != nil {
			return parsedDetailLink{}, false, err
		}
		return parsedDetailLink{
			node: link,
			id:   id,
			slug: slug,
			url:  detailURL,
		}, true, nil
	}
	return parsedDetailLink{}, false, nil
}

func parseDetailHref(baseURL string, href string) (id string, slug string, detailURL string, err error) {
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Host == "" || base.User != nil {
		return "", "", "", errors.New("invalid NETHD base URL")
	}
	reference, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", "", "", errors.New("invalid NETHD detail URL")
	}
	parsed := base.ResolveReference(reference)
	if parsed.User != nil {
		return "", "", "", errors.New("NETHD detail URL contains user info")
	}
	if !strings.EqualFold(base.Scheme, parsed.Scheme) || !strings.EqualFold(base.Host, parsed.Host) {
		return "", "", "", errors.New("NETHD detail URL is outside the tracker origin")
	}
	path := strings.TrimSpace(parsed.Path)
	lowerPath := strings.ToLower(strings.TrimPrefix(path, "/"))
	if lowerPath == "details.php" || strings.HasSuffix(lowerPath, "/details.php") {
		if id := strings.TrimSpace(parsed.Query().Get("id")); isDecimalID(id) {
			parsed.RawQuery = url.Values{"id": {id}}.Encode()
			parsed.Fragment = ""
			parsed.RawFragment = ""
			return id, "", parsed.String(), nil
		}
		return "", "", "", errors.New("NETHD detail URL has no numeric torrent id")
	}
	if match := seoNameFirstPattern.FindStringSubmatch(path); len(match) == 3 {
		parsed.RawQuery = ""
		parsed.Fragment = ""
		parsed.RawFragment = ""
		return match[2], match[1], parsed.String(), nil
	}
	if match := seoIDFirstPattern.FindStringSubmatch(path); len(match) == 3 {
		parsed.RawQuery = ""
		parsed.Fragment = ""
		parsed.RawFragment = ""
		return match[1], match[2], parsed.String(), nil
	}
	return "", "", "", errors.New("NETHD detail URL has an unsupported shape")
}

func isLoginLocation(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && strings.Contains(strings.ToLower(parsed.Path), "login")
}

func looksLikeLoginPage(root *xhtml.Node) bool {
	forms := commonhttp.FindNodes(root, func(node *xhtml.Node) bool {
		return node.Type == xhtml.ElementNode && node.Data == "form"
	})
	for _, form := range forms {
		if isLoginLocation(commonhttp.Attr(form, "action")) {
			return true
		}
	}
	return false
}

func resultTables(root *xhtml.Node) []*xhtml.Node {
	tables := commonhttp.FindNodes(root, func(node *xhtml.Node) bool {
		return node.Type == xhtml.ElementNode && node.Data == "table"
	})
	result := make([]*xhtml.Node, 0, len(tables))
	for _, table := range tables {
		classifiesResults := false
		for className := range strings.FieldsSeq(commonhttp.Attr(table, "class")) {
			if strings.Contains(strings.ToLower(className), "torrent") {
				classifiesResults = true
				break
			}
		}
		if classifiesResults || tableHasDetailCandidate(table) {
			result = append(result, table)
		}
	}
	return result
}

func tableHasDetailCandidate(table *xhtml.Node) bool {
	return commonhttp.FirstNode(table, func(node *xhtml.Node) bool {
		return node.Type == xhtml.ElementNode && node.Data == "a" && isDetailHrefCandidate(commonhttp.Attr(node, "href"))
	}) != nil
}

func isDetailHrefCandidate(href string) bool {
	parsed, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return strings.Contains(strings.ToLower(href), "details.php")
	}
	lowerPath := strings.ToLower(strings.Trim(strings.TrimSpace(parsed.Path), "/"))
	if lowerPath == "details.php" || strings.HasSuffix(lowerPath, "/details.php") {
		return true
	}
	if strings.Contains(lowerPath, "/") {
		return false
	}
	return strings.Contains(lowerPath, "-torrent-") || strings.HasPrefix(lowerPath, "torrent-")
}

func isDecimalID(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func detectResolution(value string) string {
	lower := strings.ToLower(value)
	for _, resolution := range []string{"4320p", "2160p", "1080p", "1080i", "720p", "576p", "576i", "480p", "480i"} {
		if strings.Contains(lower, resolution) {
			return resolution
		}
	}
	return ""
}
