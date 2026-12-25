package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	defaultReleaseOwner        = "cropflre"
	defaultReleaseRepo         = "nowen-reader"
	defaultReleaseAPIBaseURL   = "https://api.github.com"
	defaultReleaseWebBaseURL   = "https://github.com"
	defaultReleaseCacheTTL         = 15 * time.Minute
	defaultReleaseFailCacheTTL     = 5 * time.Minute
	defaultContributorsCacheTTL    = 1 * time.Hour
	defaultContributorsFailCacheTTL = 10 * time.Minute
	releaseFetchTimeout            = 8 * time.Second
	maxReleaseBodyBytes            = 2 << 20 // 2 MiB
)

var releaseAssetHrefRE = regexp.MustCompile(`href="([^"]*\/releases\/download\/[^"]+)"`)

// ReleaseAsset describes a downloadable file attached to a GitHub Release.
type ReleaseAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	ContentType        string `json:"contentType"`
	BrowserDownloadURL string `json:"browserDownloadUrl"`
}

// LatestReleasePayload is the JSON response returned by GET /api/releases/latest.
type LatestReleasePayload struct {
	Available   bool           `json:"available"`
	Tag         string         `json:"tag,omitempty"`
	Version     string         `json:"version,omitempty"`
	Name        string         `json:"name,omitempty"`
	HTMLURL     string         `json:"htmlUrl,omitempty"`
	PublishedAt string         `json:"publishedAt,omitempty"`
	Prerelease  bool           `json:"prerelease,omitempty"`
	Draft       bool           `json:"draft,omitempty"`
	Assets      []ReleaseAsset `json:"assets,omitempty"`
	Reason      string         `json:"reason,omitempty"`
}

// Contributor describes a GitHub repository contributor.
type Contributor struct {
	Login         string `json:"login"`
	AvatarURL     string `json:"avatarUrl"`
	HTMLURL       string `json:"htmlUrl"`
	Contributions int    `json:"contributions"`
}

// ContributorsPayload is the JSON response returned by GET /api/releases/contributors.
type ContributorsPayload struct {
	Available    bool          `json:"available"`
	Contributors []Contributor `json:"contributors,omitempty"`
	Reason       string        `json:"reason,omitempty"`
}

type githubContributorAPIItem struct {
	Login         string `json:"login"`
	AvatarURL     string `json:"avatar_url"`
	HTMLURL       string `json:"html_url"`
	Type          string `json:"type"`
	Contributions int    `json:"contributions"`
}

type githubReleaseAPIResponse struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Prerelease  bool   `json:"prerelease"`
	Draft       bool   `json:"draft"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		ContentType        string `json:"content_type"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type cachedRelease struct {
	at      time.Time
	ttl     time.Duration
	payload LatestReleasePayload
}

type releaseInFlight struct {
	done    chan struct{}
	payload LatestReleasePayload
}

type releaseFetcher struct {
	owner        string
	repo         string
	apiBaseURL   string
	webBaseURL   string
	token        string
	cacheTTL     time.Duration
	failCacheTTL time.Duration
	httpClient   *http.Client
	now          func() time.Time

	mu          sync.Mutex
	lastSuccess *LatestReleasePayload
	lastETag    string
	current     *cachedRelease
	inFlight    *releaseInFlight

	contribMu          sync.Mutex
	contribCacheTTL    time.Duration
	contribFailTTL     time.Duration
	contribLastSuccess *ContributorsPayload
	contribLastETag    string
	contribCurrent     *cachedContributors
	contribInFlight    *contributorsInFlight
}

type cachedContributors struct {
	at      time.Time
	ttl     time.Duration
	payload ContributorsPayload
}

type contributorsInFlight struct {
	done    chan struct{}
	payload ContributorsPayload
}

func newDefaultReleaseFetcher() *releaseFetcher {
	owner := strings.TrimSpace(os.Getenv("NOWEN_RELEASE_OWNER"))
	if owner == "" {
		owner = defaultReleaseOwner
	}
	repo := strings.TrimSpace(os.Getenv("NOWEN_RELEASE_REPO"))
	if repo == "" {
		repo = defaultReleaseRepo
	}
	token := strings.TrimSpace(os.Getenv("NOWEN_GITHUB_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}

	return newReleaseFetcher(
		owner,
		repo,
		defaultReleaseAPIBaseURL,
		defaultReleaseWebBaseURL,
		token,
		parseDurationMsEnv("NOWEN_RELEASE_CACHE_MS", defaultReleaseCacheTTL),
		parseDurationMsEnv("NOWEN_RELEASE_FAIL_CACHE_MS", defaultReleaseFailCacheTTL),
		nil,
	)
}

func newReleaseFetcher(
	owner, repo, apiBaseURL, webBaseURL, token string,
	cacheTTL, failCacheTTL time.Duration,
	client *http.Client,
) *releaseFetcher {
	webParsed, _ := url.Parse(strings.TrimRight(webBaseURL, "/"))
	apiParsed, _ := url.Parse(strings.TrimRight(apiBaseURL, "/"))

	if client == nil {
		client = &http.Client{
			Timeout: releaseFetchTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("too many redirects")
				}
				if webParsed != nil && strings.EqualFold(req.URL.Host, webParsed.Host) {
					return nil
				}
				if apiParsed != nil && strings.EqualFold(req.URL.Host, apiParsed.Host) {
					return nil
				}
				return fmt.Errorf("redirect to disallowed host %q", req.URL.Host)
			},
		}
	}

	return &releaseFetcher{
		owner:           owner,
		repo:            repo,
		apiBaseURL:      strings.TrimRight(apiBaseURL, "/"),
		webBaseURL:      strings.TrimRight(webBaseURL, "/"),
		token:           token,
		cacheTTL:        cacheTTL,
		failCacheTTL:    failCacheTTL,
		contribCacheTTL: defaultContributorsCacheTTL,
		contribFailTTL:  defaultContributorsFailCacheTTL,
		httpClient:      client,
		now:             time.Now,
	}
}

func parseDurationMsEnv(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	ms, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ms < 1000 {
		return fallback
	}
	return time.Duration(ms) * time.Millisecond
}

var (
	defaultReleaseFetcherOnce sync.Once
	defaultReleaseFetcherInst *releaseFetcher
)

func getDefaultReleaseFetcher() *releaseFetcher {
	defaultReleaseFetcherOnce.Do(func() {
		defaultReleaseFetcherInst = newDefaultReleaseFetcher()
	})
	return defaultReleaseFetcherInst
}

// GetLatestRelease handles GET /api/releases/latest.
// It proxies GitHub's latest release metadata with caching, ETag support,
// and an HTML release-page fallback when the REST API rate-limits.
func GetLatestRelease(c *gin.Context) {
	payload := getDefaultReleaseFetcher().GetLatest(c.Request.Context())
	c.JSON(http.StatusOK, payload)
}

// GetContributors handles GET /api/releases/contributors.
// It proxies GitHub's repository contributors list with caching and ETag support.
func GetContributors(c *gin.Context) {
	payload := getDefaultReleaseFetcher().GetContributors(c.Request.Context())
	c.JSON(http.StatusOK, payload)
}

func (f *releaseFetcher) GetContributors(ctx context.Context) ContributorsPayload {
	now := f.now()

	f.contribMu.Lock()
	if f.contribCurrent != nil && now.Sub(f.contribCurrent.at) < f.contribCurrent.ttl {
		payload := cloneContributorsPayload(f.contribCurrent.payload)
		f.contribMu.Unlock()
		return payload
	}
	if f.contribInFlight != nil {
		flight := f.contribInFlight
		f.contribMu.Unlock()
		select {
		case <-flight.done:
			return cloneContributorsPayload(flight.payload)
		case <-ctx.Done():
			return ContributorsPayload{
				Available: false,
				Reason:    ctx.Err().Error(),
			}
		}
	}

	flight := &contributorsInFlight{done: make(chan struct{})}
	f.contribInFlight = flight
	etag := f.contribLastETag
	var priorSuccess *ContributorsPayload
	if f.contribLastSuccess != nil {
		copied := cloneContributorsPayload(*f.contribLastSuccess)
		priorSuccess = &copied
	}
	f.contribMu.Unlock()

	refreshCtx, cancel := context.WithTimeout(context.Background(), releaseFetchTimeout*2)
	defer cancel()

	payload, nextETag, isSuccess := f.refreshContributors(refreshCtx, etag, priorSuccess)

	f.contribMu.Lock()
	ttl := f.contribFailTTL
	if isSuccess {
		copied := cloneContributorsPayload(payload)
		f.contribLastSuccess = &copied
		f.contribLastETag = nextETag
		ttl = f.contribCacheTTL
	}
	f.contribCurrent = &cachedContributors{
		at:      f.now(),
		ttl:     ttl,
		payload: cloneContributorsPayload(payload),
	}
	flight.payload = cloneContributorsPayload(payload)
	f.contribInFlight = nil
	close(flight.done)
	f.contribMu.Unlock()

	return payload
}

func (f *releaseFetcher) refreshContributors(
	ctx context.Context,
	etag string,
	priorSuccess *ContributorsPayload,
) (ContributorsPayload, string, bool) {
	payload, nextETag, notModified, err := f.fetchContributorsFromGitHubAPI(ctx, etag)
	if err == nil {
		if notModified && priorSuccess != nil {
			return *priorSuccess, etag, true
		}
		if !notModified {
			return payload, nextETag, true
		}
		err = fmt.Errorf("GitHub API returned 304 without cached contributors")
	}

	if priorSuccess != nil {
		return *priorSuccess, etag, false
	}
	return ContributorsPayload{
		Available: false,
		Reason:    err.Error(),
	}, "", false
}

func (f *releaseFetcher) fetchContributorsFromGitHubAPI(
	ctx context.Context,
	etag string,
) (ContributorsPayload, string, bool, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/contributors?per_page=30", f.apiBaseURL, url.PathEscape(f.owner), url.PathEscape(f.repo))
	reqCtx, cancel := context.WithTimeout(ctx, releaseFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ContributorsPayload{}, "", false, err
	}
	req.Header.Set("User-Agent", fmt.Sprintf("%s-%s-server", f.owner, f.repo))
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if f.token != "" {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return ContributorsPayload{}, "", false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return ContributorsPayload{}, etag, true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ContributorsPayload{}, "", false, fmt.Errorf("GitHub API %d %s", resp.StatusCode, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBodyBytes))
	if err != nil {
		return ContributorsPayload{}, "", false, err
	}

	var raw []githubContributorAPIItem
	if err := json.Unmarshal(body, &raw); err != nil {
		return ContributorsPayload{}, "", false, fmt.Errorf("invalid GitHub contributors JSON: %w", err)
	}

	contributors := make([]Contributor, 0, len(raw))
	for _, item := range raw {
		login := strings.TrimSpace(item.Login)
		if login == "" || strings.EqualFold(item.Type, "Bot") || strings.HasSuffix(strings.ToLower(login), "[bot]") {
			continue
		}
		htmlURL := strings.TrimSpace(item.HTMLURL)
		if htmlURL == "" {
			htmlURL = fmt.Sprintf("https://github.com/%s", url.PathEscape(login))
		}
		contributors = append(contributors, Contributor{
			Login:         login,
			AvatarURL:     strings.TrimSpace(item.AvatarURL),
			HTMLURL:       htmlURL,
			Contributions: item.Contributions,
		})
	}

	return ContributorsPayload{
		Available:    true,
		Contributors: contributors,
	}, resp.Header.Get("ETag"), false, nil
}

func cloneContributorsPayload(src ContributorsPayload) ContributorsPayload {
	dst := src
	if src.Contributors != nil {
		dst.Contributors = make([]Contributor, len(src.Contributors))
		copy(dst.Contributors, src.Contributors)
	}
	return dst
}

func (f *releaseFetcher) GetLatest(ctx context.Context) LatestReleasePayload {
	now := f.now()

	f.mu.Lock()
	if f.current != nil && now.Sub(f.current.at) < f.current.ttl {
		payload := cloneReleasePayload(f.current.payload)
		f.mu.Unlock()
		return payload
	}
	if f.inFlight != nil {
		flight := f.inFlight
		f.mu.Unlock()
		select {
		case <-flight.done:
			return cloneReleasePayload(flight.payload)
		case <-ctx.Done():
			return LatestReleasePayload{
				Available: false,
				Reason:    ctx.Err().Error(),
			}
		}
	}

	flight := &releaseInFlight{done: make(chan struct{})}
	f.inFlight = flight
	etag := f.lastETag
	var priorSuccess *LatestReleasePayload
	if f.lastSuccess != nil {
		copied := cloneReleasePayload(*f.lastSuccess)
		priorSuccess = &copied
	}
	f.mu.Unlock()

	// Decouple upstream refresh from a single caller's cancellation so shared waiters still get a result.
	refreshCtx, cancel := context.WithTimeout(context.Background(), releaseFetchTimeout*2)
	defer cancel()

	payload, nextETag, isSuccess := f.refresh(refreshCtx, etag, priorSuccess)

	f.mu.Lock()
	ttl := f.failCacheTTL
	if isSuccess {
		copied := cloneReleasePayload(payload)
		f.lastSuccess = &copied
		f.lastETag = nextETag
		ttl = f.cacheTTL
	}
	f.current = &cachedRelease{
		at:      f.now(),
		ttl:     ttl,
		payload: cloneReleasePayload(payload),
	}
	flight.payload = cloneReleasePayload(payload)
	f.inFlight = nil
	close(flight.done)
	f.mu.Unlock()

	return payload
}

func (f *releaseFetcher) refresh(
	ctx context.Context,
	etag string,
	priorSuccess *LatestReleasePayload,
) (LatestReleasePayload, string, bool) {
	payload, nextETag, notModified, apiErr := f.fetchLatestFromGitHubAPI(ctx, etag)
	if apiErr == nil {
		if notModified && priorSuccess != nil {
			return *priorSuccess, etag, true
		}
		if !notModified {
			return payload, nextETag, true
		}
		apiErr = fmt.Errorf("GitHub API returned 304 without cached release")
	}

	pagePayload, pageErr := f.fetchLatestFromReleasePage(ctx)
	if pageErr == nil {
		return pagePayload, "", true
	}

	if priorSuccess != nil {
		return *priorSuccess, etag, false
	}

	return LatestReleasePayload{
		Available: false,
		Reason:    fmt.Sprintf("%v; Release page fallback failed: %v", apiErr, pageErr),
	}, "", false
}

func (f *releaseFetcher) fetchLatestFromGitHubAPI(
	ctx context.Context,
	etag string,
) (LatestReleasePayload, string, bool, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", f.apiBaseURL, url.PathEscape(f.owner), url.PathEscape(f.repo))
	reqCtx, cancel := context.WithTimeout(ctx, releaseFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return LatestReleasePayload{}, "", false, err
	}
	req.Header.Set("User-Agent", fmt.Sprintf("%s-%s-server", f.owner, f.repo))
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if f.token != "" {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return LatestReleasePayload{}, "", false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return LatestReleasePayload{}, etag, true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		remaining := resp.Header.Get("X-RateLimit-Remaining")
		reset := resp.Header.Get("X-RateLimit-Reset")
		extra := ""
		if remaining != "" {
			extra = fmt.Sprintf(" (rate-limit remaining=%s reset=%s)", remaining, reset)
		}
		return LatestReleasePayload{}, "", false, fmt.Errorf("GitHub API %d %s%s", resp.StatusCode, resp.Status, extra)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBodyBytes))
	if err != nil {
		return LatestReleasePayload{}, "", false, err
	}

	var raw githubReleaseAPIResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return LatestReleasePayload{}, "", false, fmt.Errorf("invalid GitHub API JSON: %w", err)
	}

	assets := make([]ReleaseAsset, 0, len(raw.Assets))
	for _, asset := range raw.Assets {
		if asset.Name == "" || asset.BrowserDownloadURL == "" {
			continue
		}
		ct := asset.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		assets = append(assets, ReleaseAsset{
			Name:               asset.Name,
			Size:               asset.Size,
			ContentType:        ct,
			BrowserDownloadURL: asset.BrowserDownloadURL,
		})
	}

	tag := strings.TrimSpace(raw.TagName)
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		name = tag
	}

	return LatestReleasePayload{
		Available:   true,
		Tag:         tag,
		Version:     strings.TrimPrefix(tag, "v"),
		Name:        name,
		HTMLURL:     strings.TrimSpace(raw.HTMLURL),
		PublishedAt: strings.TrimSpace(raw.PublishedAt),
		Prerelease:  raw.Prerelease,
		Draft:       raw.Draft,
		Assets:      assets,
	}, resp.Header.Get("ETag"), false, nil
}

func (f *releaseFetcher) fetchLatestFromReleasePage(ctx context.Context) (LatestReleasePayload, error) {
	webBase, err := url.Parse(f.webBaseURL)
	if err != nil {
		return LatestReleasePayload{}, err
	}

	latestURL := fmt.Sprintf("%s/%s/%s/releases/latest", f.webBaseURL, url.PathEscape(f.owner), url.PathEscape(f.repo))
	reqCtx, cancel := context.WithTimeout(ctx, releaseFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, latestURL, nil)
	if err != nil {
		return LatestReleasePayload{}, err
	}
	req.Header.Set("User-Agent", fmt.Sprintf("%s-%s-server", f.owner, f.repo))
	req.Header.Set("Accept", "text/html")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return LatestReleasePayload{}, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return LatestReleasePayload{}, fmt.Errorf("GitHub Release page %d %s", resp.StatusCode, resp.Status)
	}

	resolvedURL := resp.Request.URL
	tagMarker := fmt.Sprintf("/%s/%s/releases/tag/", f.owner, f.repo)
	if !strings.EqualFold(resolvedURL.Host, webBase.Host) || !strings.HasPrefix(resolvedURL.Path, tagMarker) {
		return LatestReleasePayload{}, fmt.Errorf("GitHub Release page did not resolve to a release tag")
	}

	encodedTag := strings.TrimSuffix(strings.TrimPrefix(resolvedURL.Path, tagMarker), "/")
	tag, err := url.PathUnescape(encodedTag)
	if err != nil || strings.TrimSpace(tag) == "" {
		return LatestReleasePayload{}, fmt.Errorf("GitHub Release page returned an empty tag")
	}

	assetsURL := fmt.Sprintf("%s/%s/%s/releases/expanded_assets/%s", f.webBaseURL, url.PathEscape(f.owner), url.PathEscape(f.repo), url.PathEscape(tag))
	assetsReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, assetsURL, nil)
	if err != nil {
		return LatestReleasePayload{}, err
	}
	assetsReq.Header.Set("User-Agent", fmt.Sprintf("%s-%s-server", f.owner, f.repo))
	assetsReq.Header.Set("Accept", "text/html")

	assetsResp, err := f.httpClient.Do(assetsReq)
	if err != nil {
		return LatestReleasePayload{}, err
	}
	defer assetsResp.Body.Close()

	if assetsResp.StatusCode < 200 || assetsResp.StatusCode >= 300 {
		return LatestReleasePayload{}, fmt.Errorf("GitHub assets page %d %s", assetsResp.StatusCode, assetsResp.Status)
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(assetsResp.Body, maxReleaseBodyBytes))
	if err != nil {
		return LatestReleasePayload{}, err
	}

	downloadPrefix := fmt.Sprintf("/%s/%s/releases/download/", f.owner, f.repo)
	matches := releaseAssetHrefRE.FindAllStringSubmatch(string(bodyBytes), -1)
	seen := make(map[string]struct{}, len(matches))
	assets := make([]ReleaseAsset, 0, len(matches))

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		href := html.UnescapeString(match[1])
		ref, err := url.Parse(href)
		if err != nil {
			continue
		}
		assetURL := webBase.ResolveReference(ref)
		if !strings.EqualFold(assetURL.Host, webBase.Host) || !strings.HasPrefix(assetURL.Path, downloadPrefix) {
			continue
		}
		parts := strings.Split(assetURL.Path, "/")
		if len(parts) == 0 {
			continue
		}
		name, err := url.PathUnescape(parts[len(parts)-1])
		if err != nil || name == "" {
			continue
		}
		fullURL := assetURL.String()
		if _, exists := seen[fullURL]; exists {
			continue
		}
		seen[fullURL] = struct{}{}
		assets = append(assets, ReleaseAsset{
			Name:               name,
			Size:               0,
			ContentType:        "application/octet-stream",
			BrowserDownloadURL: fullURL,
		})
	}

	if len(assets) == 0 {
		return LatestReleasePayload{}, fmt.Errorf("GitHub assets page returned no downloadable assets")
	}

	return LatestReleasePayload{
		Available: true,
		Tag:       tag,
		Version:   strings.TrimPrefix(tag, "v"),
		Name:      tag,
		HTMLURL:   resolvedURL.String(),
		Assets:    assets,
	}, nil
}

func cloneReleasePayload(src LatestReleasePayload) LatestReleasePayload {
	dst := src
	if src.Assets != nil {
		dst.Assets = make([]ReleaseAsset, len(src.Assets))
		copy(dst.Assets, src.Assets)
	}
	return dst
}
