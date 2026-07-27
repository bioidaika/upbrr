// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/autobrr/upbrr/internal/httpclient"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/internal/trackers/impl/commonhttp"
	"github.com/autobrr/upbrr/internal/trackers/impl/standalone"
	"github.com/autobrr/upbrr/pkg/api"
)

const uploadFormPath = "/takeupload.php"

var (
	uploadSEONameFirstPattern = regexp.MustCompile(`(?i)(?:^|/)[^/?#]*-torrent-(\d+)\.html(?:$|[?#])`)
	uploadSEOIDFirstPattern   = regexp.MustCompile(`(?i)(?:^|/)torrent-(\d+)(?:-|\.html|$)`)
)

type uploadState struct {
	baseURL       string
	torrentPath   string
	description   string
	releaseName   string
	fields        map[string]string
	blockedReason string
}

type preparedSubmission struct {
	baseURL     string
	torrentPath string
	torrentData []byte
	body        []byte
	contentType string
	cookies     []*http.Cookie
	client      *http.Client
	meta        api.UploadSubject
	dbPath      string
	logger      api.Logger
}

func prepareUpload(ctx context.Context, req trackers.PreparationInput) (trackers.PreparedOperation, error) {
	return prepareUploadAt(ctx, req, defaultBaseURL, nil)
}

func prepareUploadAt(
	ctx context.Context,
	req trackers.PreparationInput,
	baseURL string,
	httpClient *http.Client,
) (trackers.PreparedOperation, error) {
	if err := standalone.ValidatePreparation(ctx, req, validationPolicy()); err != nil {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: validate preparation: %w", err)
	}
	state, trackerCookies, err := prepareUploadState(ctx, req, baseURL)
	if err != nil {
		return trackers.PreparedOperation{}, err
	}
	preview := buildUploadPreview(state)
	if req.Intent != trackers.PreparationIntentUpload {
		return trackers.NewPreparedOperation(preview, nil, nil), nil
	}
	if state.blockedReason != "" {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: NETHD %s", state.blockedReason)
	}

	torrentData, err := os.ReadFile(state.torrentPath)
	if err != nil {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: NETHD read prepared torrent: %w", err)
	}
	body, contentType, err := commonhttp.BuildMultipartPayload(state.fields, []commonhttp.FileField{{
		FieldName:   "file",
		FileName:    trackerName + ".torrent",
		Content:     torrentData,
		ContentType: "application/x-bittorrent",
	}})
	if err != nil {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: %w", err)
	}
	client := httpclient.CloneWithTimeout(httpClient, httpclient.UploadTimeout)
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	submission := preparedSubmission{
		baseURL:     state.baseURL,
		torrentPath: state.torrentPath,
		torrentData: append([]byte(nil), torrentData...),
		body:        append([]byte(nil), body...),
		contentType: contentType,
		cookies:     cloneCookies(trackerCookies),
		client:      client,
		meta:        req.Meta,
		dbPath:      req.Runtime.DBPath,
		logger:      req.Logger,
	}
	return trackers.NewPreparedOperation(preview, func(submitCtx context.Context) (api.UploadSummary, error) {
		return submitPreparedUpload(submitCtx, submission)
	}, nil), nil
}

func prepareUploadState(
	ctx context.Context,
	req trackers.PreparationInput,
	baseURL string,
) (uploadState, []*http.Cookie, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return uploadState{}, nil, errors.New("trackers: NETHD base URL is required")
	}
	trackerCookies, err := loadCookies(ctx, req.Runtime.DBPath, baseURL)
	if err != nil {
		return uploadState{}, nil, err
	}
	torrentPath, err := trackers.PreparedUploadTorrentPath(req.Meta)
	if err != nil {
		return uploadState{}, nil, fmt.Errorf("trackers: NETHD prepared upload torrent: %w", err)
	}
	assets, err := trackers.PreparedDescriptionAssets(req.Assets)
	if err != nil {
		trackers.LogDescriptionAssetResolutionFailure(req.Logger, req.Tracker, err)
		assets = trackers.DescriptionAssets{}
	}
	description := buildDescription(req, assets)
	fields, err := buildPayload(req, description)
	if err != nil {
		return uploadState{}, nil, err
	}
	blockedReason := ""
	if announceErr := validateAnnounceURL(req.TrackerConfig.AnnounceURL); announceErr != nil {
		blockedReason = announceErr.Error()
	}
	return uploadState{
		baseURL:       baseURL,
		torrentPath:   torrentPath,
		description:   description,
		releaseName:   fields["name"],
		fields:        fields,
		blockedReason: blockedReason,
	}, trackerCookies, nil
}

func buildUploadPreview(state uploadState) api.TrackerDryRunEntry {
	return standalone.BuildPreview(standalone.PreviewSpec{
		Tracker:          trackerName,
		BlockedReason:    state.blockedReason,
		ReleaseName:      state.releaseName,
		DescriptionGroup: descriptionGroup,
		Description:      state.description,
		Endpoint:         state.baseURL + uploadFormPath,
		Payload:          state.fields,
		Files: []api.TrackerDryRunFile{{
			Field:   "file",
			Path:    state.torrentPath,
			Present: strings.TrimSpace(state.torrentPath) != "",
		}},
	})
}

func submitPreparedUpload(ctx context.Context, state preparedSubmission) (api.UploadSummary, error) {
	logger := state.logger
	if logger == nil {
		logger = api.NopLogger{}
	}
	logger.Infof("trackers: starting upload tracker=%s", trackerName)
	submittedTorrentPath, err := writeSubmittedTorrentSnapshot(state.torrentPath, state.torrentData)
	if err != nil {
		return api.UploadSummary{}, err
	}
	retainSubmittedTorrent := false
	defer func() {
		if !retainSubmittedTorrent {
			_ = os.Remove(submittedTorrentPath)
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, state.baseURL+uploadFormPath, bytes.NewReader(state.body))
	if err != nil {
		return api.UploadSummary{}, fmt.Errorf("trackers: NETHD request build: %w", err)
	}
	req.Header.Set("Content-Type", state.contentType)
	req.Header.Set("User-Agent", "upbrr")
	commonhttp.ApplyCookies(req, state.cookies)
	resp, err := state.client.Do(req)
	if err != nil {
		return api.UploadSummary{}, fmt.Errorf("trackers: NETHD upload request: %w", err)
	}
	defer resp.Body.Close()
	_, responsePreview, err := commonhttp.ReadUploadResponseBody(resp, false, commonhttp.DefaultResponsePreviewBytes)
	if err != nil {
		return api.UploadSummary{}, fmt.Errorf("trackers: NETHD read upload response: %w", err)
	}

	successCandidate := isRedirectStatus(resp.StatusCode)
	torrentID, torrentURL, resultErr := parseUploadResult(state.baseURL, resp.Header.Get("Location"))
	if successCandidate && resultErr == nil && torrentID != "" {
		logger.Infof("trackers: upload succeeded tracker=%s torrent_id=%s", trackerName, torrentID)
		retainSubmittedTorrent = true
		return api.UploadSummary{
			Uploaded: 1,
			UploadedTorrents: []api.UploadedTorrent{{
				Tracker:     trackerName,
				TorrentID:   torrentID,
				TorrentURL:  torrentURL,
				DownloadURL: state.baseURL + "/download.php?id=" + url.QueryEscape(torrentID),
				TorrentPath: submittedTorrentPath,
			}},
		}, nil
	}

	_, _ = commonhttp.WriteFailureArtifact(state.meta, state.dbPath, trackerName, "upload_failure", responsePreview, ".html")
	if resultErr != nil && successCandidate {
		return api.UploadSummary{}, fmt.Errorf("trackers: NETHD invalid upload redirect: %w", resultErr)
	}
	if successCandidate {
		return api.UploadSummary{}, errors.New("trackers: NETHD upload redirect missing torrent id")
	}
	return api.UploadSummary{}, commonhttp.UploadHTTPError(trackerName, resp.StatusCode, responsePreview)
}

func writeSubmittedTorrentSnapshot(preparedPath string, payload []byte) (string, error) {
	if len(payload) == 0 {
		return "", errors.New("trackers: NETHD prepared torrent is empty")
	}
	file, err := os.CreateTemp(filepath.Dir(preparedPath), ".nethd-submitted-*.torrent")
	if err != nil {
		return "", fmt.Errorf("trackers: NETHD create submitted torrent snapshot: %w", err)
	}
	path := file.Name()
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(path)
		}
	}()
	if _, err := file.Write(payload); err != nil {
		return "", fmt.Errorf("trackers: NETHD write submitted torrent snapshot: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("trackers: NETHD close submitted torrent snapshot: %w", err)
	}
	keep = true
	return path, nil
}

func parseUploadResult(baseURL string, location string) (string, string, error) {
	resolved, err := resolveSameOriginURL(baseURL, location)
	if err != nil {
		return "", "", err
	}
	parsed, err := url.Parse(resolved)
	if err != nil {
		return "", "", fmt.Errorf("parse detail redirect: %w", err)
	}

	torrentID := ""
	if strings.EqualFold(strings.TrimRight(parsed.Path, "/"), "/details.php") {
		torrentID = strings.TrimSpace(parsed.Query().Get("id"))
	}
	if torrentID == "" {
		for _, pattern := range []*regexp.Regexp{uploadSEONameFirstPattern, uploadSEOIDFirstPattern} {
			if match := pattern.FindStringSubmatch(parsed.EscapedPath()); len(match) == 2 {
				torrentID = match[1]
				break
			}
		}
	}
	if !isDecimalID(torrentID) {
		return "", "", errors.New("redirect did not contain a numeric torrent id")
	}
	if strings.EqualFold(strings.TrimRight(parsed.Path, "/"), "/details.php") {
		parsed.RawQuery = url.Values{"id": {torrentID}}.Encode()
	} else {
		parsed.RawQuery = ""
	}
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return torrentID, parsed.String(), nil
}

func resolveSameOriginURL(baseURL string, rawURL string) (string, error) {
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", fmt.Errorf("parse base URL: %w", err)
	}
	if strings.TrimSpace(rawURL) == "" {
		return "", errors.New("empty redirect URL")
	}
	reference, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("parse redirect URL: %w", err)
	}
	resolved := base.ResolveReference(reference)
	if resolved.User != nil {
		return "", errors.New("redirect target contains user info")
	}
	if !strings.EqualFold(base.Scheme, resolved.Scheme) || !strings.EqualFold(base.Host, resolved.Host) {
		return "", errors.New("redirect target is outside the tracker origin")
	}
	return resolved.String(), nil
}

func isRedirectStatus(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	default:
		return false
	}
}
