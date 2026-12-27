// Package update finds out which build of the toolkit is the latest one.
package update

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The manifest is a sha256sum line. The archive name has the commit in it.
var manifest = regexp.MustCompile(`^[0-9a-f]{64} [ *]steammutator-([0-9a-f]{40})\.tar\.gz$`)

// URL returns where CI publishes builds of a GitHub repository.
func URL(repo string) string {
	return "https://github.com/" + repo + "/releases/download/Nightly-Rolling"
}

// Latest returns the commit of the latest build published below baseURL.
func Latest(baseURL string) (string, error) {
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(baseURL + "/latest")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", baseURL, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil {
		return "", err
	}
	match := manifest.FindStringSubmatch(strings.TrimSpace(string(data)))
	if match == nil {
		return "", fmt.Errorf("%s: unexpected response", baseURL)
	}
	return match[1], nil
}
