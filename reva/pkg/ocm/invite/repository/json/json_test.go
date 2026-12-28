// Copyright 2018-2023 CERN
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// In applying this license, CERN does not waive the privileges and immunities
// granted to it by virtue of its status as an Intergovernmental Organization
// or submit itself to any jurisdiction.

package json

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	userpb "github.com/cs3org/go-cs3apis/cs3/identity/user/v1beta1"
	invitepb "github.com/cs3org/go-cs3apis/cs3/ocm/invite/v1beta1"
	typespb "github.com/cs3org/go-cs3apis/cs3/types/v1beta1"
	"github.com/opencloud-eu/opencloud/reva/pkg/ocm/invite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestManager(t *testing.T) *manager {
	t.Helper()
	config := map[string]interface{}{
		"file": filepath.Join(t.TempDir(), "ocm-invites.json"),
	}
	mgr, err := New(config)
	if err != nil {
		t.Fatalf("error initializing invite manager: %v", err)
	}

	return mgr.(*manager)
}

func TestFailedSaveAndRetry(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := t.Context()
	owner := &userpb.UserId{OpaqueId: "alice"}
	first := &userpb.User{Id: &userpb.UserId{OpaqueId: "bob"}}
	second := &userpb.User{Id: &userpb.UserId{OpaqueId: "carol"}}
	third := &userpb.User{Id: &userpb.UserId{OpaqueId: "dave"}}
	token := &invitepb.InviteToken{Token: "invite"}
	require.NoError(t, mgr.AddRemoteUser(ctx, owner, first))
	require.NoError(t, mgr.AddRemoteUser(ctx, owner, second))

	file := mgr.config.File
	before, err := loadOrCreate(file)
	require.NoError(t, err)
	dir := filepath.Dir(file)
	require.NoError(t, os.Rename(dir, dir+".offline"))
	assert.Error(t, mgr.AddToken(ctx, token))
	assert.Error(t, mgr.AddRemoteUser(ctx, owner, third))
	assert.Error(t, mgr.DeleteRemoteUser(ctx, owner, first.Id))
	require.NoError(t, os.Rename(dir+".offline", dir))
	assert.Equal(t, before, mgr.model)

	// A later save must not persist any of the failed changes.
	other := &invitepb.InviteToken{Token: "other"}
	require.NoError(t, mgr.AddToken(ctx, other))
	reopened, err := loadOrCreate(file)
	require.NoError(t, err)
	before.Invites[other.Token] = other
	assert.Equal(t, before, reopened)

	require.NoError(t, mgr.AddToken(ctx, token))
	require.NoError(t, mgr.AddRemoteUser(ctx, owner, third))
	require.NoError(t, mgr.DeleteRemoteUser(ctx, owner, first.Id))
	reopened, err = loadOrCreate(file)
	require.NoError(t, err)
	assert.Equal(t, mgr.model, reopened)
	assert.Equal(t, token, reopened.Invites[token.Token])
	assert.ElementsMatch(t, []*userpb.User{second, third}, reopened.AcceptedUsers[owner.OpaqueId])
}

func TestSaveReplacesSymlinkTarget(t *testing.T) {
	mgr := setupTestManager(t)
	file := mgr.config.File
	target := file + ".data"
	require.NoError(t, os.Rename(file, target))
	require.NoError(t, os.Chmod(target, 0640))
	require.NoError(t, os.Symlink(filepath.Base(target), file))
	before, err := os.Stat(target)
	require.NoError(t, err)

	token := &invitepb.InviteToken{Token: "invite"}
	require.NoError(t, mgr.AddToken(t.Context(), token))
	link, err := os.Readlink(file)
	require.NoError(t, err)
	assert.Equal(t, filepath.Base(target), link)
	after, err := os.Stat(target)
	require.NoError(t, err)
	assert.False(t, os.SameFile(before, after))
	assert.Equal(t, before.Mode(), after.Mode())
	reopened, err := loadOrCreate(file)
	require.NoError(t, err)
	assert.Equal(t, token, reopened.Invites[token.Token])
}

func TestAddToken(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := context.Background()

	// Test data
	token := &invitepb.InviteToken{
		Token: "test-token",
		UserId: &userpb.UserId{
			OpaqueId: "user1",
		},
		Expiration: &typespb.Timestamp{
			Seconds: uint64(time.Now().Add(24 * time.Hour).Unix()),
		},
	}

	// Add token
	err := mgr.AddToken(ctx, token)
	assert.NoError(t, err)

	// Check if the token was added correctly
	storedToken, err := mgr.GetToken(ctx, token.Token)
	assert.NoError(t, err)
	assert.Equal(t, token, storedToken)
}

func TestGetToken_NotFound(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := context.Background()

	// Try to get a non-existent token
	_, err := mgr.GetToken(ctx, "non-existent-token")
	assert.ErrorIs(t, err, invite.ErrTokenNotFound)
}

func TestListTokens(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := context.Background()

	initiator := &userpb.UserId{
		OpaqueId: "user1",
	}

	// Add some tokens
	token1 := &invitepb.InviteToken{
		Token:  "token1",
		UserId: initiator,
	}
	token2 := &invitepb.InviteToken{
		Token:  "token2",
		UserId: initiator,
	}

	_ = mgr.AddToken(ctx, token1)
	_ = mgr.AddToken(ctx, token2)

	// List tokens
	tokens, err := mgr.ListTokens(ctx, initiator)
	assert.NoError(t, err)
	assert.Len(t, tokens, 2)
}

func TestAddRemoteUser(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := context.Background()

	initiator := &userpb.UserId{
		OpaqueId: "user1",
	}

	remoteUser := &userpb.User{
		Id: &userpb.UserId{
			OpaqueId: "remoteUser1",
		},
	}

	// Add remote user
	err := mgr.AddRemoteUser(ctx, initiator, remoteUser)
	assert.NoError(t, err)

	// Retrieve remote user and verify
	storedUser, err := mgr.GetRemoteUser(ctx, initiator, remoteUser.Id)
	assert.NoError(t, err)
	assert.Equal(t, remoteUser, storedUser)
}

func TestRemoteUserProviderPort(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := t.Context()
	owner := &userpb.UserId{OpaqueId: "alice"}
	contact := func(idp string) *userpb.User {
		return &userpb.User{Id: &userpb.UserId{OpaqueId: "marie", Idp: idp}}
	}
	first := contact("peer.example:8443")
	other := contact("other.example:8443")
	secondPort := contact("peer.example:9443")
	for _, user := range []*userpb.User{first, other, secondPort} {
		assert.NoError(t, mgr.AddRemoteUser(ctx, owner, user))
		got, err := mgr.GetRemoteUser(ctx, owner, user.Id)
		assert.NoError(t, err)
		assert.Equal(t, user, got)
	}

	duplicate := contact("https://Peer.example:9443")
	assert.ErrorIs(t, mgr.AddRemoteUser(ctx, owner, duplicate), invite.ErrUserAlreadyAccepted)
	got, err := mgr.GetRemoteUser(ctx, owner, duplicate.Id)
	assert.NoError(t, err)
	assert.Equal(t, secondPort, got)
	_, err = mgr.GetRemoteUser(ctx, owner, &userpb.UserId{OpaqueId: "Marie", Idp: duplicate.Id.Idp})
	assert.Error(t, err)

	assert.NoError(t, mgr.DeleteRemoteUser(ctx, owner, duplicate.Id))
	remaining, err := mgr.FindRemoteUsers(ctx, owner, "")
	assert.NoError(t, err)
	assert.ElementsMatch(t, []*userpb.User{first, other}, remaining)
}

func TestDeleteRemoteUser_Ambiguous(t *testing.T) {
	const long, short, legacy = "https://peer.example:8443", "peer.example:8443", "http://peer.example/path"
	owner := &userpb.UserId{OpaqueId: "alice"}
	for _, stored := range [][]string{{long, short}, {short, long}, {legacy, legacy}} {
		for _, requested := range stored {
			t.Run(stored[0]+" first, delete "+requested, func(t *testing.T) {
				mgr := setupTestManager(t)
				file := mgr.config.File
				var contacts []*userpb.User
				for _, idp := range stored {
					contacts = append(contacts, &userpb.User{Id: &userpb.UserId{OpaqueId: "marie", Idp: idp}})
				}
				// AddRemoteUser refuses the second one, but older files can have both
				before, err := json.Marshal(inviteModel{File: file, AcceptedUsers: map[string][]*userpb.User{"alice": contacts}})
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(file, before, 0600))
				mgr.model, err = loadOrCreate(file)
				require.NoError(t, err)

				id := &userpb.UserId{OpaqueId: "marie", Idp: requested}
				assert.Error(t, mgr.DeleteRemoteUser(t.Context(), owner, id))

				var left []string
				users, err := mgr.FindRemoteUsers(t.Context(), owner, "")
				assert.NoError(t, err)
				for _, u := range users {
					left = append(left, u.GetId().GetIdp())
				}
				assert.Equal(t, stored, left)
				after, err := os.ReadFile(file)
				assert.NoError(t, err)
				assert.Equal(t, string(before), string(after))

				// both are the same user, so the contact can still be read
				_, err = mgr.GetRemoteUser(t.Context(), owner, id)
				assert.NoError(t, err)
			})
		}
	}
}

func TestIDPsEqual(t *testing.T) {
	assert.True(t, idpsEqual("peer.example", "https://Peer.example"))
	assert.True(t, idpsEqual("192.0.2.1:8443", "https://192.0.2.1:8443"))
	assert.True(t, idpsEqual("[2001:db8::1]:8443", "https://[2001:DB8::1]:8443"))
	assert.False(t, idpsEqual("https://peer.example:8443", "https://peer.example:9443"))
	assert.False(t, idpsEqual("https://peer.example:443", "peer.example"))
	assert.False(t, idpsEqual("https://user@peer.example", "peer.example"))
	assert.True(t, idpsEqual("", ""))
	assert.False(t, idpsEqual("", "peer.example"))
	// what is no valid provider only equals itself
	assert.True(t, idpsEqual("http://peer.example/path", "http://peer.example/path"))
	assert.False(t, idpsEqual("http://peer.example/path", "http://Peer.example/path"))
	assert.False(t, idpsEqual("http://peer.example/path", "https://peer.example/path"))
	assert.False(t, idpsEqual("http://peer.example/path", "peer.example"))
	assert.False(t, idpsEqual("https://[", "["))
}

func TestDeleteRemoteUser_LegacyProvider(t *testing.T) {
	mgr := setupTestManager(t)
	owner := &userpb.UserId{OpaqueId: "alice"}
	contact := func(idp string) *userpb.User {
		return &userpb.User{Id: &userpb.UserId{OpaqueId: "marie", Idp: idp}}
	}
	legacy, other := contact("http://peer.example/path"), contact("peer.example")
	assert.NoError(t, mgr.AddRemoteUser(t.Context(), owner, other))
	assert.NoError(t, mgr.AddRemoteUser(t.Context(), owner, legacy))

	assert.NoError(t, mgr.DeleteRemoteUser(t.Context(), owner, contact("http://peer.example/path").Id))

	model, err := loadOrCreate(mgr.config.File)
	assert.NoError(t, err)
	for _, users := range [][]*userpb.User{mgr.model.AcceptedUsers["alice"], model.AcceptedUsers["alice"]} {
		if assert.Len(t, users, 1) {
			assert.Equal(t, "peer.example", users[0].GetId().GetIdp())
		}
	}
}

func TestGetRemoteUser_NotFound(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := context.Background()

	initiator := &userpb.UserId{
		OpaqueId: "user1",
	}

	// Try to get a non-existent remote user
	_, err := mgr.GetRemoteUser(ctx, initiator, &userpb.UserId{OpaqueId: "non-existent"})
	assert.Error(t, err)
}

func TestDeleteRemoteUser(t *testing.T) {
	mgr := setupTestManager(t)
	ctx := context.Background()

	initiator := &userpb.UserId{
		OpaqueId: "user1",
	}

	remoteUser1 := &userpb.User{
		Id: &userpb.UserId{
			OpaqueId: "remoteUser1",
		},
	}
	remoteUser2 := &userpb.User{
		Id: &userpb.UserId{
			OpaqueId: "remoteUser2",
		},
	}
	remoteUser3 := &userpb.User{
		Id: &userpb.UserId{
			OpaqueId: "remoteUser3",
		},
	}

	// Add remote users
	err := mgr.AddRemoteUser(ctx, initiator, remoteUser1)
	assert.NoError(t, err)
	err = mgr.AddRemoteUser(ctx, initiator, remoteUser2)
	assert.NoError(t, err)
	err = mgr.AddRemoteUser(ctx, initiator, remoteUser3)
	assert.NoError(t, err)

	// Delete remote user
	err = mgr.DeleteRemoteUser(ctx, initiator, remoteUser2.Id)
	assert.NoError(t, err)

	// Try to get the deleted user
	_, err = mgr.GetRemoteUser(ctx, initiator, remoteUser1.Id)
	assert.NoError(t, err)
	_, err = mgr.GetRemoteUser(ctx, initiator, remoteUser2.Id)
	assert.Error(t, err)
	_, err = mgr.GetRemoteUser(ctx, initiator, remoteUser3.Id)
	assert.NoError(t, err)

	// a removal that can't be saved fails
	assert.NoError(t, os.RemoveAll(filepath.Dir(mgr.config.File)))
	assert.Error(t, mgr.DeleteRemoteUser(ctx, initiator, remoteUser3.Id))
}
