package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

var manifestAccept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

func getUpstreamDigest(ctx context.Context, image string) (string, error) {
	registry, repo, tag := parseImageRef(image)
	url := fmt.Sprintf("https://%s/v2/%s/manifests/%s", registry, repo, tag)

	resp, err := doManifestHead(ctx, url, "")
	if err != nil {
		return "", err
	}

	if resp.StatusCode == http.StatusUnauthorized {
		token, err := fetchBearerToken(ctx, resp, repo)
		if err != nil {
			return "", fmt.Errorf("auth failed: %w", err)
		}
		resp, err = doManifestHead(ctx, url, token)
		if err != nil {
			return "", err
		}
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry returned %d for %s", resp.StatusCode, url)
	}

	digest := resp.Header.Get("Docker-Content-Digest")
	if digest == "" {
		return "", fmt.Errorf("no Docker-Content-Digest header in response")
	}
	return digest, nil
}

func doManifestHead(ctx context.Context, url, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", manifestAccept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	return resp, nil
}

func parseImageRef(image string) (registry, repo, tag string) {
	tag = "latest"
	if i := strings.LastIndex(image, ":"); i > 0 && !strings.Contains(image[i:], "/") {
		tag = image[i+1:]
		image = image[:i]
	}

	parts := strings.SplitN(image, "/", 2)
	if len(parts) == 1 {
		return "registry-1.docker.io", "library/" + image, tag
	}
	if strings.Contains(parts[0], ".") || strings.Contains(parts[0], ":") {
		return parts[0], parts[1], tag
	}
	return "registry-1.docker.io", image, tag
}

func fetchBearerToken(ctx context.Context, challengeResp *http.Response, repo string) (string, error) {
	authHeader := challengeResp.Header.Get("Www-Authenticate")
	if authHeader == "" {
		return "", fmt.Errorf("no Www-Authenticate header")
	}

	realm := extractParam(authHeader, "realm")
	service := extractParam(authHeader, "service")
	if realm == "" {
		return "", fmt.Errorf("no realm in Www-Authenticate header")
	}

	tokenURL := fmt.Sprintf("%s?service=%s&scope=repository:%s:pull", realm, service, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.Token == "" {
		return "", fmt.Errorf("empty token from %s", tokenURL)
	}
	return result.Token, nil
}

func extractParam(header, key string) string {
	search := key + `="`
	i := strings.Index(header, search)
	if i < 0 {
		return ""
	}
	start := i + len(search)
	end := strings.Index(header[start:], `"`)
	if end < 0 {
		return ""
	}
	return header[start : start+end]
}
