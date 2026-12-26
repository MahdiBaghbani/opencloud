// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package ocm_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	provider "github.com/cs3org/go-cs3apis/cs3/storage/provider/v1beta1"
	"github.com/stretchr/testify/require"
)

// The OCM specification forbids to follow a redirect of a WebDAV request with a login.
func TestNoRedirect(t *testing.T) {
	followed := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		followed = true
		_, _ = io.WriteString(w, "from another server")
	}))
	t.Cleanup(other.Close)
	fs, ctx := mountShare(t, provider.ResourceType_RESOURCE_TYPE_CONTAINER, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PROPFIND" {
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, propfindResponse("d", ""))
			return
		}
		http.Redirect(w, r, other.URL, http.StatusFound)
	})

	_, _, err := fs.Download(ctx, &provider.Reference{Path: "/share-1/file.txt"}, func(*provider.ResourceInfo) bool { return true })

	require.Error(t, err)
	require.False(t, followed)
}
