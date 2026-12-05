package apihub_test

import (
	"fmt"
	"log"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	bootstrapApihubSpecApiID     = "tf-boot-spec-api"
	bootstrapApihubSpecVersionID = "tf-boot-spec-ver"
)

var (
	bootstrapApihubSpecMu             sync.Mutex
	bootstrapApihubSpecProjCache      string
	bootstrapApihubSpecLinterDisabled = make(map[string]bool)
	bootstrapApihubSpecApiReady       = make(map[string]bool)
	bootstrapApihubSpecVerReady       = make(map[string]bool)
	bootstrapApihubSpecDepReady       = make(map[string]bool)
)

// BootstrapApihubSpecProject returns a project with an ACTIVE API Hub instance
// in us-central1. When not running in VCR mode, if the configured test project
// already has an ACTIVE instance it is reused directly; otherwise
// BootstrapApihubInstanceProject provisions or reuses the isolated bootstrapped
// project.
func BootstrapApihubSpecProject(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubProjectID()
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapApihubSpecMu.Lock()
	if bootstrapApihubSpecProjCache != "" {
		project := bootstrapApihubSpecProjCache
		bootstrapApihubSpecMu.Unlock()
		return project
	}
	bootstrapApihubSpecMu.Unlock()

	if os.Getenv("VCR_MODE") == "" {
		testProject := envvar.GetTestProjectFromEnv()
		if testProject != "" && lookupApihubInstanceStateNoRetry(config, testProject) == "ACTIVE" {
			ensureApihubStandardLinterDisabled(t, config, testProject)
			bootstrapApihubSpecMu.Lock()
			bootstrapApihubSpecProjCache = testProject
			bootstrapApihubSpecMu.Unlock()
			return testProject
		}
	}

	project := BootstrapApihubInstanceProject(t)
	ensureApihubStandardLinterDisabled(t, config, project)
	bootstrapApihubSpecMu.Lock()
	bootstrapApihubSpecProjCache = project
	bootstrapApihubSpecMu.Unlock()
	return project
}

// ensureApihubStandardLinterDisabled disables the default `standard-linter`
// system plugin on the bootstrapped spec test project so async background
// linting does not race with `lint_response` updates or `ImportStateVerify`
// checks after OpenAPI spec create/update calls.
func ensureApihubStandardLinterDisabled(t *testing.T, config *transport_tpg.Config, project string) {
	t.Helper()

	if project == "" {
		return
	}

	bootstrapApihubSpecMu.Lock()
	defer bootstrapApihubSpecMu.Unlock()

	if bootstrapApihubSpecLinterDisabled[project] {
		return
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	pluginURL := fmt.Sprintf("%sprojects/%s/locations/%s/plugins/standard-linter", baseURL, project, bootstrapApihubLocation)
	res, err := apihubBootstrapRequest(config, project, "GET", pluginURL, nil)
	if err != nil {
		if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			bootstrapApihubSpecLinterDisabled[project] = true
			return
		}
		t.Fatalf("Bootstrapping failed. Error getting API Hub standard-linter plugin in %s: %s", project, err)
	}
	if state, _ := res["state"].(string); state != "DISABLED" {
		log.Printf("[DEBUG] Disabling API Hub standard-linter plugin in %s for deterministic spec tests", project)
		if _, err := apihubBootstrapRequest(config, project, "POST", pluginURL+":disable", map[string]interface{}{}); err != nil {
			t.Fatalf("Bootstrapping failed. Error disabling API Hub standard-linter plugin in %s: %s", project, err)
		}
	}

	bootstrapApihubSpecLinterDisabled[project] = true
}

// BootstrapApihubSpecApi ensures a persistent API Hub API exists for spec
// acceptance tests and returns its API ID.
func BootstrapApihubSpecApi(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubSpecApiID
	}

	project := BootstrapApihubSpecProject(t)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil || project == "" {
		return ""
	}

	bootstrapApihubSpecMu.Lock()
	defer bootstrapApihubSpecMu.Unlock()

	if bootstrapApihubSpecApiReady[project] {
		return bootstrapApihubSpecApiID
	}

	ensureApihubSpecApi(t, config, project)
	bootstrapApihubSpecApiReady[project] = true
	return bootstrapApihubSpecApiID
}

// BootstrapApihubSpecVersion ensures a persistent API Hub API version exists
// for spec acceptance tests and returns its version ID.
func BootstrapApihubSpecVersion(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubSpecVersionID
	}

	project := BootstrapApihubSpecProject(t)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil || project == "" {
		return ""
	}

	bootstrapApihubSpecMu.Lock()
	defer bootstrapApihubSpecMu.Unlock()

	if !bootstrapApihubSpecApiReady[project] {
		ensureApihubSpecApi(t, config, project)
		bootstrapApihubSpecApiReady[project] = true
	}

	if bootstrapApihubSpecVerReady[project] {
		return bootstrapApihubSpecVersionID
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions/%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID, bootstrapApihubSpecVersionID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub version %s in %s: %s", bootstrapApihubSpecVersionID, project, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions?versionId=%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID, bootstrapApihubSpecVersionID)
		log.Printf("[DEBUG] Creating bootstrapped API Hub version %s in %s", bootstrapApihubSpecVersionID, project)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": "Terraform Bootstrapped Spec Test Version",
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub version %s in %s: %s", bootstrapApihubSpecVersionID, project, err)
		}
	}

	bootstrapApihubSpecVerReady[project] = true
	return bootstrapApihubSpecVersionID
}

// BootstrapApihubSpecDeployment ensures a persistent API Hub deployment exists
// for spec acceptance tests and returns its full resource name.
func BootstrapApihubSpecDeployment(t *testing.T, deploymentID string) string {
	t.Helper()

	project := BootstrapApihubSpecProject(t)
	fullName := fmt.Sprintf("projects/%s/locations/%s/deployments/%s", project, bootstrapApihubLocation, deploymentID)

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return fullName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil || project == "" {
		return ""
	}

	bootstrapApihubSpecMu.Lock()
	defer bootstrapApihubSpecMu.Unlock()

	cacheKey := project + "/" + deploymentID
	if bootstrapApihubSpecDepReady[cacheKey] {
		return fullName
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/deployments/%s", baseURL, project, bootstrapApihubLocation, deploymentID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub deployment %s in %s: %s", deploymentID, project, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/deployments?deploymentId=%s", baseURL, project, bootstrapApihubLocation, deploymentID)
		log.Printf("[DEBUG] Creating bootstrapped API Hub deployment %s in %s", deploymentID, project)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": fmt.Sprintf("Terraform Bootstrapped Spec Test Deployment %s", deploymentID),
			"deploymentType": map[string]interface{}{
				"enumValues": map[string]interface{}{
					"values": []map[string]interface{}{
						{"id": "apigee"},
					},
				},
			},
			"resourceUri": fmt.Sprintf("https://example.com/deployments/%s", deploymentID),
			"endpoints":   []string{fmt.Sprintf("https://example.com/endpoints/%s", deploymentID)},
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub deployment %s in %s: %s", deploymentID, project, err)
		}
	}

	bootstrapApihubSpecDepReady[cacheKey] = true
	return fullName
}

func ensureApihubSpecApi(t *testing.T, config *transport_tpg.Config, project string) {
	t.Helper()

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err == nil {
		return
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Bootstrapping failed. Error getting API Hub API %s in %s: %s", bootstrapApihubSpecApiID, project, err)
	}
	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis?apiId=%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID)
	log.Printf("[DEBUG] Creating bootstrapped API Hub API %s in %s", bootstrapApihubSpecApiID, project)
	_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
		"displayName": "Terraform Bootstrapped Spec Test API",
	})
	if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
		t.Fatalf("Bootstrapping failed. Error creating API Hub API %s in %s: %s", bootstrapApihubSpecApiID, project, err)
	}
}

func lookupApihubInstanceStateNoRetry(config *transport_tpg.Config, project string) string {
	lookupURL := fmt.Sprintf("%sprojects/%s/locations/%s/apiHubInstances:lookup", transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation)
	res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    lookupURL,
		UserAgent: config.UserAgent,
		Timeout:   1 * time.Minute,
	})
	if err != nil {
		return ""
	}
	inst, ok := res["apiHubInstance"].(map[string]interface{})
	if !ok || inst == nil {
		return ""
	}
	state, _ := inst["state"].(string)
	return state
}
