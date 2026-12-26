// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/opencloud-eu/opencloud/reva/internal/http/services/ocmd"
)

// A new share has a secret in it. It only goes to the address it was sent to, signed or not.
func TestNoRedirect(t *testing.T) {
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	c, err := New(&Config{})
	require.NoError(t, err)

	_, err = c.NewShare(t.Context(), server.URL+"/ocm", &NewShareRequest{Protocols: ocmd.Protocols{&ocmd.WebDAV{}}})

	require.Error(t, err)
	require.False(t, reached)
}
