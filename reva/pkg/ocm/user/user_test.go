// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package user

import (
	"testing"

	userpb "github.com/cs3org/go-cs3apis/cs3/identity/user/v1beta1"
	"github.com/stretchr/testify/require"
)

func TestFormatLocalUserFederatedID(t *testing.T) {
	for name, tc := range map[string]struct{ opaqueID, idp, domain, want string }{
		"no issuer":                    {"alice", "", "peer.example", "alice@peer.example"},
		"domain as issuer":             {"alice", "peer.example", "peer.example", "alice@peer.example@peer.example"},
		"domain and port as issuer":    {"alice", "peer.example:9200", "peer.example:9200", "alice@peer.example:9200@peer.example:9200"},
		"issuer without the port":      {"alice", "peer.example", "peer.example:9200", "alice@peer.example@peer.example:9200"},
		"URL as issuer":                {"alice", "https://peer.example", "peer.example", "alice@https://peer.example@peer.example"},
		"URL as domain":                {"alice", "peer.example", "https://peer.example", "alice@peer.example@peer.example"},
		"another issuer":               {"alice", "https://login.example", "peer.example", "alice@https://login.example@peer.example"},
		"foreign grantee, no domain":   {"marie", "here.example", "", "marie@here.example"},
		"foreign grantee, with issuer": {"marie@https://login.example", "here.example", "", "marie@https://login.example@here.example"},
	} {
		t.Run(name, func(t *testing.T) {
			id := &userpb.UserId{OpaqueId: tc.opaqueID, Idp: tc.idp}
			require.Equal(t, tc.want, FormatOCMUser(LocalUserFederatedID(id, tc.domain)))
		})
	}
}
