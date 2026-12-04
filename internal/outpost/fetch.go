package outpost

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var ErrNoActiveEndpoint = errors.New("outpost: no endpoint has answered yet")

func (client *Client) Fetch(ctx context.Context, path string) (*http.Response, error) {
	base := client.ActiveEndpoint()
	if base == "" {
		return nil, ErrNoActiveEndpoint
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return nil, fmt.Errorf("outpost: fetch %s: %w", path, err)
	}
	request.Header.Set("Authorization", "Bearer "+client.credential)
	response, err := client.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("outpost: fetch %s: %w", path, err)
	}
	return response, nil
}
