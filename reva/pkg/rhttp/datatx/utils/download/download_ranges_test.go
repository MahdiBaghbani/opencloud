// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package download

import (
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// A Content-Length that is too small cuts off the end of a multipart response.
func TestMultipleRangesAreComplete(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/docs/report.pdf", nil)
	r.Header.Set("Range", "bytes=0-1,3-4")
	w := httptest.NewRecorder()

	GetOrHeadFile(w, r, fakeFS{content: "hello"}, "storage$space", nil)

	require.Equal(t, http.StatusPartialContent, w.Code)
	require.Equal(t, strconv.Itoa(w.Body.Len()), w.Header().Get("Content-Length"))
	_, params, err := mime.ParseMediaType(w.Header().Get("Content-Type"))
	require.NoError(t, err)
	parts := multipart.NewReader(w.Body, params["boundary"])
	for _, want := range []struct{ contentRange, body string }{
		{"bytes 0-1/5", "he"},
		{"bytes 3-4/5", "lo"},
	} {
		part, err := parts.NextPart()
		require.NoError(t, err)
		require.Equal(t, want.contentRange, part.Header.Get("Content-Range"))
		body, err := io.ReadAll(part)
		require.NoError(t, err)
		require.Equal(t, want.body, string(body))
	}
	_, err = parts.NextPart()
	require.Equal(t, io.EOF, err, "the closing boundary is missing")
}
