// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	ocmprovider "github.com/cs3org/go-cs3apis/cs3/ocm/provider/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/opencloud-eu/opencloud/reva/pkg/ocm/provider/authorizer/json"
)

func TestAuthorizer_WholeNames(t *testing.T) {
	entry := func(domain string) string {
		return `{"domain": "` + domain + `", "services": [{"endpoint": {"type": {"name": "OCM"}, "path": "https://` + domain + `/ocm/"}, "host": "` + domain + `"}]}`
	}
	providers := filepath.Join(t.TempDir(), "providers.json")
	require.NoError(t, os.WriteFile(providers, []byte("["+entry("nextcloud.uni.test")+","+entry("cloud.uni.test")+","+
		entry("port.uni.test:9200")+","+entry(`.*\\.example\\.org`)+","+entry(`^fixed\\.uni\\.test$`)+","+entry(`half\\.pattern`)+"]"), 0600))
	authorizer, err := json.New(map[string]interface{}{"providers": providers})
	require.NoError(t, err)

	for domain, allowed := range map[string]bool{
		"cloud.uni.test":                   true,
		"Cloud.Uni.Test":                   true,
		"cloud.uni.test:8443":              true, // an entry without a port is for every port
		"port.uni.test":                    false,
		"port.uni.test:9300":               false,
		"one.example.org":                  true,
		"one.example.org:9200":             true,
		"fixed.uni.test":                   true,
		"fixed.uni.test:8443":              false, // this pattern ends the name itself
		"cloud.uni.test.attacker.example":  false,
		"one.example.org.attacker.example": false,
		"xcloud.uni.test":                  false,
		"cloudxuni.test":                   false,
		"a.half.pattern.b":                 false,
		"https:///cloud.uni.test":          false, // no name at all
	} {
		err := authorizer.IsProviderAllowed(context.Background(), &ocmprovider.ProviderInfo{Domain: domain})
		assert.Equal(t, allowed, err == nil, domain)
	}

	for domain, found := range map[string]string{
		"cloud.uni.test":                  "cloud.uni.test", // not nextcloud.uni.test, which is first in the list
		"cloud.uni.test:8443":             "cloud.uni.test:8443",
		"uni.test":                        "",
		"cloud.uni.test.attacker.example": "",
	} {
		info, err := authorizer.GetInfoByDomain(context.Background(), domain)
		assert.Equal(t, found == "", err != nil, domain)
		assert.Equal(t, found, info.GetDomain(), domain)
	}
}

func TestAuthorizer_LookupOrder(t *testing.T) {
	entry := func(name, domain string) string {
		return `{"name": "` + name + `", "domain": "` + domain + `", "services": [{"endpoint": {"type": {"name": "OCM"}}, "host": "` + domain + `"}]}`
	}
	providers := filepath.Join(t.TempDir(), "providers.json")
	require.NoError(t, os.WriteFile(providers, []byte("["+entry("pattern", `.*\\.uni\\.test`)+","+entry("with port", "cloud.uni.test:9200")+","+
		entry("exact", "cloud.uni.test")+","+entry("only with port", "port.uni.test:9200")+"]"), 0600))
	authorizer, err := json.New(map[string]interface{}{"providers": providers})
	require.NoError(t, err)

	for domain, want := range map[string]struct{ name, domain string }{
		"cloud.uni.test":      {"exact", "cloud.uni.test"},
		"Cloud.Uni.Test":      {"exact", "cloud.uni.test"},
		"cloud.uni.test:9200": {"with port", "cloud.uni.test:9200"},
		"port.uni.test":       {"only with port", "port.uni.test:9200"}, // the lookup leaves out the port
		"other.uni.test":      {"pattern", "other.uni.test"},
		"other.uni.test:8443": {"pattern", "other.uni.test:8443"},
		"Other.Uni.Test":      {}, // unlike names, patterns are case sensitive
	} {
		info, err := authorizer.GetInfoByDomain(context.Background(), domain)
		assert.Equal(t, want.name == "", err != nil, domain)
		assert.Equal(t, want.name, info.GetName(), domain)
		assert.Equal(t, want.domain, info.GetDomain(), domain)
	}
}
