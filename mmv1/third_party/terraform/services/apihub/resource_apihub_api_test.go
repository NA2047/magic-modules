package apihub_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccApihubApi_selectedVersionAndForceDestroy(t *testing.T) {
	t.Parallel()

	project := BootstrapApihubInstanceProject(t)
	randomSuffix := acctest.RandString(t, 10)
	apiID := "tf-test-api-ver-" + randomSuffix

	context := map[string]interface{}{
		"project": project,
		"api_id":  apiID,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApihubApiDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApihubApi_selectedVersionBase(context),
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "force_destroy", "location"},
			},
			{
				PreConfig: func() {
					testAccApihubApiCreateVersion(t, project, apiID, "version-1", "Version 1")
					testAccApihubApiCreateVersion(t, project, apiID, "version-2", "Version 2")
				},
				Config: testAccApihubApi_selectedVersionSet(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "force_destroy", "location"},
			},
			{
				Config: testAccApihubApi_selectedVersionUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "force_destroy", "location"},
			},
			{
				Config: testAccApihubApi_selectedVersionBase(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "force_destroy", "location"},
			},
		},
	})
}

func testAccApihubApiCreateVersion(t *testing.T, project, apiID, versionID, displayName string) {
	t.Helper()

	config := acctest.GoogleProviderConfig(t)
	url := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions?versionId=%s",
		transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation, apiID, versionID)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    url,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"displayName": displayName,
		},
		Timeout: 2 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Error creating API Hub version %s for API %s: %s", versionID, apiID, err)
	}
}

func testAccApihubApi_selectedVersionBase(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project       = "%{project}"
  location      = "us-central1"
  api_id        = "%{api_id}"
  display_name  = "API With Versions"
  force_destroy = true
}
`, context)
}

func testAccApihubApi_selectedVersionSet(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project          = "%{project}"
  location         = "us-central1"
  api_id           = "%{api_id}"
  display_name     = "API With Versions"
  selected_version = "projects/%{project}/locations/us-central1/apis/%{api_id}/versions/version-1"
  force_destroy    = true
}
`, context)
}

func testAccApihubApi_selectedVersionUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project          = "%{project}"
  location         = "us-central1"
  api_id           = "%{api_id}"
  display_name     = "API With Versions"
  selected_version = "projects/%{project}/locations/us-central1/apis/%{api_id}/versions/version-2"
  force_destroy    = true
}
`, context)
}
