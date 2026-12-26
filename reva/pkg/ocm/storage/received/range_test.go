// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package ocm_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	provider "github.com/cs3org/go-cs3apis/cs3/storage/provider/v1beta1"
	"github.com/stretchr/testify/require"

	"github.com/opencloud-eu/opencloud/reva/pkg/rhttp/datatx/utils/download"
)

// A part of a received file can be read, a video player or a resumed download asks for it.
func TestDownloadRange(t *testing.T) {
	const content = "0123456789"
	for name, tc := range map[string]struct {
		asked, body, sent string
		whole             bool // the owner's server sends the whole file for a range
	}{
		"from the start":               {asked: "bytes=0-", body: content},
		"a part":                       {asked: "bytes=2-4", body: "234", sent: "bytes=2-9"},
		"the end":                      {asked: "bytes=-3", body: "789", sent: "bytes=7-9"},
		"a part, owner sends the file": {asked: "bytes=2-4", body: "234", sent: "bytes=2-9", whole: true},
	} {
		t.Run(name, func(t *testing.T) {
			sent := ""
			fs, ctx := mountShare(t, provider.ResourceType_RESOURCE_TYPE_CONTAINER, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "PROPFIND" {
					w.WriteHeader(http.StatusMultiStatus)
					_, _ = io.WriteString(w, strings.Replace(propfindResponse("d", ""), "<d:prop>", "<d:prop><d:getcontentlength>10</d:getcontentlength>", 1))
					return
				}
				sent = r.Header.Get("Range")
				if tc.whole {
					r.Header.Del("Range")
				}
				http.ServeContent(w, r, "file.txt", time.Time{}, strings.NewReader(content))
			})
			r := httptest.NewRequest(http.MethodGet, "/share-1/file.txt", nil).WithContext(ctx)
			r.Header.Set("Range", tc.asked)
			w := httptest.NewRecorder()

			download.GetOrHeadFile(w, r, fs, "", nil)

			require.Equal(t, http.StatusPartialContent, w.Code)
			require.Equal(t, tc.body, w.Body.String())
			require.Equal(t, tc.sent, sent)
		})
	}
}

// With several ranges the download seeks in a goroutine, and a cancelled one closes the file meanwhile.
func TestCloseWhileSeeking(t *testing.T) {
	asked, closed := make(chan struct{}), make(chan struct{})
	dropped := make(chan bool, 1)
	fs, ctx := mountShare(t, provider.ResourceType_RESOURCE_TYPE_CONTAINER, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "PROPFIND":
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, strings.Replace(propfindResponse("d", ""), "<d:prop>", "<d:prop><d:getcontentlength>10</d:getcontentlength>", 1))
		case r.Header.Get("Range") == "":
			_, _ = io.WriteString(w, "0123456789")
		default:
			close(asked)
			<-closed
			// the rest of the part never comes, so the request only ends when the reader closes the part
			w.Header().Set("Content-Length", "8")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, "2")
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				dropped <- true
			case <-time.After(5 * time.Second):
				dropped <- false
			}
		}
	})
	_, content, err := fs.Download(ctx, &provider.Reference{Path: "/share-1/file.txt"}, func(*provider.ResourceInfo) bool { return true })
	require.NoError(t, err)

	seeked := make(chan error, 1)
	go func() {
		_, err := content.(io.Seeker).Seek(2, io.SeekStart)
		seeked <- err
	}()
	<-asked
	_ = content.Close()
	close(closed)

	require.ErrorIs(t, <-seeked, os.ErrClosed)
	require.True(t, <-dropped, "the response of the part stays open")
}

// The part is a second request to the owner's server. When it fails, nothing of the first one is sent.
func TestDownloadRangeSecondRequestFails(t *testing.T) {
	var sent []string
	fs, ctx := mountShare(t, provider.ResourceType_RESOURCE_TYPE_CONTAINER, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PROPFIND" {
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, strings.Replace(propfindResponse("d", ""), "<d:prop>", "<d:prop><d:getcontentlength>10</d:getcontentlength>", 1))
			return
		}
		sent = append(sent, r.Header.Get("Range"))
		if len(sent) > 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, "0123456789")
	})
	r := httptest.NewRequest(http.MethodGet, "/share-1/file.txt", nil).WithContext(ctx)
	r.Header.Set("Range", "bytes=2-4")
	w := httptest.NewRecorder()

	download.GetOrHeadFile(w, r, fs, "", nil)

	require.Equal(t, []string{"", "bytes=2-9"}, sent)
	require.Equal(t, http.StatusRequestedRangeNotSatisfiable, w.Code)
	require.Empty(t, w.Body.String())
}
