package skillimport

import (
	"context"
	"io"
	"net/http"
	"time"
)

const (
	CodeloadHost = "codeload.github.com"

	commitNamingArchiveSegment = "legacy.tar.gz"
	userAgent                  = "customcode-skill-import"
	acceptedArchiveType        = "application/x-gzip"
	fetchTimeoutSeconds        = 30
	maxArchiveMiB              = 64
	maxExtractedMiB            = 128
	bytesPerMiB                = 1 << 20
)

type Fetcher struct {
	client            *http.Client
	maxArchiveBytes   int64
	maxExtractedBytes int64
}

func NewFetcher(client *http.Client) *Fetcher {
	return &Fetcher{
		client:            client,
		maxArchiveBytes:   maxArchiveMiB * bytesPerMiB,
		maxExtractedBytes: maxExtractedMiB * bytesPerMiB,
	}
}

func ArchiveURL(ownerRepo, ref string) string {
	return "https://" + CodeloadHost + "/" + ownerRepo + "/" + commitNamingArchiveSegment + "/" + ref
}

func (f *Fetcher) download(ctx context.Context, ownerRepo, ref string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeoutSeconds*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, ArchiveURL(ownerRepo, ref), http.NoBody)
	if err != nil {
		return nil, refuse(http.StatusBadGateway, "Could not reach GitHub to fetch '%s': %v", ownerRepo, err)
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", acceptedArchiveType)
	response, err := f.client.Do(request)
	if err != nil {
		return nil, refuse(http.StatusBadGateway, "Could not reach GitHub to fetch '%s': %v", ownerRepo, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusNotFound {
		return nil, refuse(http.StatusBadGateway, "GitHub has no public repository '%s', or no ref '%s'.", ownerRepo, ref)
	}
	if response.StatusCode != http.StatusOK {
		return nil, refuse(http.StatusBadGateway, "GitHub answered %d for '%s' at '%s'.", response.StatusCode, ownerRepo, ref)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, f.maxArchiveBytes+1))
	if err != nil {
		return nil, refuse(http.StatusBadGateway, "Could not reach GitHub to fetch '%s': %v", ownerRepo, err)
	}
	if int64(len(body)) > f.maxArchiveBytes {
		return nil, refuse(http.StatusBadGateway, "'%s' is larger than this importer will download.", ownerRepo)
	}
	return body, nil
}

func (f *Fetcher) Fetch(ctx context.Context, ownerRepo, ref string) (Archive, error) {
	body, err := f.download(ctx, ownerRepo, ref)
	if err != nil {
		return Archive{}, err
	}
	return extract(ownerRepo, ref, body, f.maxExtractedBytes)
}
