// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
)

const listPageLimit = 1000

// listPage is one page of a JSON:API collection response.
type listPage[T any] struct {
	Data []T  `json:"data"`
	Meta Meta `json:"meta"`
}

// listAll GETs every page of the collection at path (already escaped, relative to the base URL) with qp plus limit=1000, following meta.paging.nextCursor until Apple stops returning one.
func listAll[T any](ctx context.Context, c *Client, path string, qp url.Values) ([]T, error) {
	var all []T
	cursor := ""

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		params := make(url.Values, len(qp)+2)
		maps.Copy(params, qp)
		params.Set("limit", strconv.Itoa(listPageLimit))
		if cursor != "" {
			params.Set("cursor", cursor)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
		if err != nil {
			return nil, err
		}
		req.URL.RawQuery = params.Encode()
		req.Header.Set("Accept", "application/json")

		page, err := fetchListPage[T](ctx, c, req)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Data...)

		next := page.Meta.Paging.NextCursor
		if next == "" {
			return all, nil
		}
		if next == cursor {
			return nil, fmt.Errorf("pagination of %s did not advance past cursor %q", path, cursor)
		}
		cursor = next
	}
}

func fetchListPage[T any](ctx context.Context, c *Client, req *http.Request) (*listPage[T], error) {
	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, c.handleErrorResponse(resp)
	}

	var page listPage[T]
	if err := json.UnmarshalRead(resp.Body, &page); err != nil {
		return nil, fmt.Errorf("failed to decode response JSON: %w", err)
	}
	return &page, nil
}
