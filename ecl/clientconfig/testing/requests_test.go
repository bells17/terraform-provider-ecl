package testing

import (
	"os"
	"testing"

	"github.com/nttcom/eclcloud/v3"
	"github.com/nttcom/terraform-provider-ecl/ecl/clientconfig"

	th "github.com/nttcom/eclcloud/v3/testhelper"
)

func TestGetCloudFromYAML(t *testing.T) {

	allClientOpts := map[string]*clientconfig.ClientOpts{
		"hawaii": &clientconfig.ClientOpts{
			Cloud:     "hawaii",
			EnvPrefix: "FOO",
		},
		"california": &clientconfig.ClientOpts{
			Cloud:     "california",
			EnvPrefix: "FOO",
		},
		"florida_insecure":   &clientconfig.ClientOpts{Cloud: "florida_insecure"},
		"florida_secure":     &clientconfig.ClientOpts{Cloud: "florida_secure"},
		"chicago":            &clientconfig.ClientOpts{Cloud: "chicago"},
		"chicago_legacy":     &clientconfig.ClientOpts{Cloud: "chicago_legacy"},
		"chicago_useprofile": &clientconfig.ClientOpts{Cloud: "chicago_useprofile"},
		"philadelphia":       &clientconfig.ClientOpts{Cloud: "philadelphia"},
	}

	expectedClouds := map[string]*clientconfig.Cloud{
		"hawaii":             &HawaiiCloudYAML,
		"california":         &CaliforniaCloudYAML,
		"florida_insecure":   &InsecureFloridaCloudYAML,
		"florida_secure":     &SecureFloridaCloudYAML,
		"chicago":            &ChicagoCloudYAML,
		"chicago_legacy":     &ChicagoCloudLegacyYAML,
		"chicago_useprofile": &ChicagoCloudUseProfileYAML,
		"philadelphia":       &PhiladelphiaCloudYAML,
	}

	for cloud, clientOpts := range allClientOpts {
		actual, err := clientconfig.GetCloudFromYAML(clientOpts)
		th.AssertNoErr(t, err)
		th.AssertDeepEquals(t, expectedClouds[cloud], actual)
	}
}

func TestAuthOptionsExplicitCloud(t *testing.T) {
	os.Unsetenv("OS_CLOUD")

	clientOpts := &clientconfig.ClientOpts{
		Cloud: "hawaii",
	}

	actual, err := clientconfig.AuthOptions(clientOpts)
	if err != nil {
		t.Fatal(err)
	}

	th.AssertDeepEquals(t, HawaiiAuthOpts, actual)
}

func TestAuthOptionsOSCLOUD(t *testing.T) {
	os.Setenv("FOO_CLOUD", "hawaii")

	clientOpts := &clientconfig.ClientOpts{
		EnvPrefix: "FOO_",
	}

	actual, err := clientconfig.AuthOptions(clientOpts)
	if err != nil {
		t.Fatal(err)
	}

	th.AssertDeepEquals(t, HawaiiAuthOpts, actual)

	os.Unsetenv("FOO_CLOUD")
}

func TestAuthOptionsCreationFromCloudsYAML(t *testing.T) {
	os.Unsetenv("OS_CLOUD")

	allClouds := map[string]*eclcloud.AuthOptions{
		"hawaii":     HawaiiAuthOpts,
		"florida":    FloridaAuthOpts,
		"california": CaliforniaAuthOpts,
		"arizona":    ArizonaAuthOpts,
		"newmexico":  NewMexicoAuthOpts,
		"nevada":     NevadaAuthOpts,
		"texas":      TexasAuthOpts,
	}

	for cloud, expected := range allClouds {
		clientOpts := &clientconfig.ClientOpts{
			Cloud: cloud,
		}

		actual, err := clientconfig.AuthOptions(clientOpts)
		th.AssertNoErr(t, err)
		th.AssertDeepEquals(t, expected, actual)

		scope, err := expected.ToTokenV3ScopeMap()
		th.AssertNoErr(t, err)

		_, err = expected.ToTokenV3CreateMap(scope)
		th.AssertNoErr(t, err)
	}
}

func TestAuthOptionsCreationFromLegacyCloudsYAML(t *testing.T) {
	os.Unsetenv("OS_CLOUD")

	allClouds := map[string]*eclcloud.AuthOptions{
		"alberta": AlbertaAuthOpts,
		"yukon":   YukonAuthOpts,
	}

	for cloud, expected := range allClouds {
		clientOpts := &clientconfig.ClientOpts{
			Cloud: cloud,
		}

		actual, err := clientconfig.AuthOptions(clientOpts)
		th.AssertNoErr(t, err)
		th.AssertDeepEquals(t, expected, actual)

		_, err = expected.ToTokenV2CreateMap()
		th.AssertNoErr(t, err)
	}
}

func TestAuthOptionsCreationFromClientConfig(t *testing.T) {
	os.Unsetenv("OS_CLOUD")

	expectedAuthOpts := map[string]*eclcloud.AuthOptions{
		"hawaii":     HawaiiAuthOpts,
		"florida":    FloridaAuthOpts,
		"california": CaliforniaAuthOpts,
		"arizona":    ArizonaAuthOpts,
		"newmexico":  NewMexicoAuthOpts,
		"nevada":     NevadaAuthOpts,
		"texas":      TexasAuthOpts,
	}

	allClientOpts := map[string]*clientconfig.ClientOpts{
		"hawaii":     HawaiiClientOpts,
		"florida":    FloridaClientOpts,
		"california": CaliforniaClientOpts,
		"arizona":    ArizonaClientOpts,
		"newmexico":  NewMexicoClientOpts,
		"nevada":     NevadaClientOpts,
		"texas":      TexasClientOpts,
	}

	for cloud, clientOpts := range allClientOpts {
		actualAuthOpts, err := clientconfig.AuthOptions(clientOpts)
		th.AssertNoErr(t, err)
		th.AssertDeepEquals(t, expectedAuthOpts[cloud], actualAuthOpts)
	}
}

func TestAuthOptionsCreationFromLegacyClientConfig(t *testing.T) {
	os.Unsetenv("OS_CLOUD")

	expectedAuthOpts := map[string]*eclcloud.AuthOptions{
		"alberta": AlbertaAuthOpts,
		"yukon":   YukonAuthOpts,
	}

	allClientOpts := map[string]*clientconfig.ClientOpts{
		"alberta": AlbertaClientOpts,
		"yukon":   YukonClientOpts,
	}

	for cloud, clientOpts := range allClientOpts {
		actualAuthOpts, err := clientconfig.AuthOptions(clientOpts)
		th.AssertNoErr(t, err)
		th.AssertDeepEquals(t, expectedAuthOpts[cloud], actualAuthOpts)
	}
}

func TestAuthOptionsCreationFromEnv(t *testing.T) {
	os.Unsetenv("OS_CLOUD")

	allEnvVars := map[string]map[string]string{
		"hawaii":     HawaiiEnvAuth,
		"florida":    FloridaEnvAuth,
		"california": CaliforniaEnvAuth,
		"arizona":    ArizonaEnvAuth,
		"newmexico":  NewMexicoEnvAuth,
		"nevada":     NevadaEnvAuth,
		"texas":      TexasEnvAuth,
	}

	expectedAuthOpts := map[string]*eclcloud.AuthOptions{
		"hawaii":     HawaiiAuthOpts,
		"florida":    FloridaAuthOpts,
		"california": CaliforniaAuthOpts,
		"arizona":    ArizonaAuthOpts,
		"newmexico":  NewMexicoAuthOpts,
		"nevada":     NevadaAuthOpts,
		"texas":      TexasAuthOpts,
	}

	for cloud, envVars := range allEnvVars {
		for k, v := range envVars {
			os.Setenv(k, v)
		}

		actualAuthOpts, err := clientconfig.AuthOptions(nil)
		th.AssertNoErr(t, err)
		th.AssertDeepEquals(t, expectedAuthOpts[cloud], actualAuthOpts)

		for k := range envVars {
			os.Unsetenv(k)
		}
	}
}

func TestAuthOptionsCreationFromLegacyEnv(t *testing.T) {
	os.Unsetenv("OS_CLOUD")

	allEnvVars := map[string]map[string]string{
		"alberta": AlbertaEnvAuth,
		"yukon":   YukonEnvAuth,
	}

	expectedAuthOpts := map[string]*eclcloud.AuthOptions{
		"alberta": AlbertaAuthOpts,
		"yukon":   YukonAuthOpts,
	}

	for cloud, envVars := range allEnvVars {
		for k, v := range envVars {
			os.Setenv(k, v)
		}

		actualAuthOpts, err := clientconfig.AuthOptions(nil)
		th.AssertNoErr(t, err)
		th.AssertDeepEquals(t, expectedAuthOpts[cloud], actualAuthOpts)

		for k := range envVars {
			os.Unsetenv(k)
		}
	}
}

func authOptsForDomains(t *testing.T, info *clientconfig.AuthInfo) *eclcloud.AuthOptions {
	t.Helper()

	for _, k := range []string{
		"OS_CLOUD", "OS_DOMAIN_ID", "OS_DOMAIN_NAME", "OS_DEFAULT_DOMAIN",
		"OS_USER_DOMAIN_ID", "OS_USER_DOMAIN_NAME",
		"OS_PROJECT_DOMAIN_ID", "OS_PROJECT_DOMAIN_NAME",
		"OS_PROJECT_ID", "OS_PROJECT_NAME", "OS_TENANT_ID", "OS_TENANT_NAME",
	} {
		t.Setenv(k, "")
	}

	info.AuthURL = "https://keystone.example.invalid/v3/"
	info.Username = "user"
	info.Password = "dummy"
	info.ProjectName = "project"

	ao, err := clientconfig.AuthOptions(&clientconfig.ClientOpts{AuthInfo: info})
	th.AssertNoErr(t, err)
	return ao
}

func TestAuthOptionsUserDomainNameWithDefaultDomain(t *testing.T) {
	ao := authOptsForDomains(t, &clientconfig.AuthInfo{
		UserDomainName: "Default",
		DefaultDomain:  "default",
	})

	th.AssertEquals(t, "Default", ao.DomainName)
	th.AssertEquals(t, "", ao.DomainID)
	// Project domain was not specified so it falls back to default_domain.
	th.AssertEquals(t, "default", ao.Scope.DomainID)
}

func TestAuthOptionsProjectDomainNameWithDefaultDomain(t *testing.T) {
	ao := authOptsForDomains(t, &clientconfig.AuthInfo{
		ProjectDomainName: "Default",
		DefaultDomain:     "default",
	})

	th.AssertEquals(t, "Default", ao.Scope.DomainName)
	th.AssertEquals(t, "", ao.Scope.DomainID)
	th.AssertEquals(t, "default", ao.DomainID)
	th.AssertEquals(t, "", ao.DomainName)
}

func TestAuthOptionsBothDomainNamesWithDefaultDomain(t *testing.T) {
	ao := authOptsForDomains(t, &clientconfig.AuthInfo{
		UserDomainName:    "Default",
		ProjectDomainName: "Default",
		DefaultDomain:     "default",
	})

	th.AssertEquals(t, "Default", ao.DomainName)
	th.AssertEquals(t, "", ao.DomainID)
	th.AssertEquals(t, "Default", ao.Scope.DomainName)
	th.AssertEquals(t, "", ao.Scope.DomainID)
}

func TestAuthOptionsNoDomainFallsBackToDefaultDomain(t *testing.T) {
	ao := authOptsForDomains(t, &clientconfig.AuthInfo{
		DefaultDomain: "default",
	})

	th.AssertEquals(t, "default", ao.DomainID)
	th.AssertEquals(t, "", ao.DomainName)
	th.AssertEquals(t, "default", ao.Scope.DomainID)
	th.AssertEquals(t, "", ao.Scope.DomainName)
}

func TestAuthOptionsDomainIDWithUserDomainName(t *testing.T) {
	ao := authOptsForDomains(t, &clientconfig.AuthInfo{
		DomainID:       "domain-id",
		UserDomainName: "Default",
		DefaultDomain:  "default",
	})

	// The user domain was given by name, so domain_id must not leak into it.
	th.AssertEquals(t, "Default", ao.DomainName)
	th.AssertEquals(t, "", ao.DomainID)
	// The project domain was not given, so it inherits domain_id.
	th.AssertEquals(t, "domain-id", ao.Scope.DomainID)
}

func TestAuthOptionsDomainNameWithUserDomainID(t *testing.T) {
	ao := authOptsForDomains(t, &clientconfig.AuthInfo{
		DomainName:   "Default",
		UserDomainID: "user-domain-id",
	})

	th.AssertEquals(t, "user-domain-id", ao.DomainID)
	th.AssertEquals(t, "", ao.DomainName)
	th.AssertEquals(t, "Default", ao.Scope.DomainName)
}
