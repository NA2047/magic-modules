package containeranalysis_test

import (
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/binaryauthorization"
	"github.com/hashicorp/terraform-provider-google/google/services/containeranalysis"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"google.golang.org/api/cloudkms/v1"
)

const testAttestationOccurrenceImageUrl = "gcr.io/cloud-marketplace/google/ubuntu1804"
const testAttestationOccurrenceImageDigest = "sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
const testAttestationOccurrencePayloadTemplate = "test-fixtures/generated_payload.json"

var testAttestationOccurrenceFullImagePath = fmt.Sprintf("%s@%s", testAttestationOccurrenceImageUrl, testAttestationOccurrenceImageDigest)

func getTestOccurrenceAttestationPayload(t *testing.T) string {
	payloadTmpl, err := ioutil.ReadFile(testAttestationOccurrencePayloadTemplate)
	if err != nil {
		t.Fatal(err.Error())
	}
	return fmt.Sprintf(string(payloadTmpl),
		testAttestationOccurrenceImageUrl,
		testAttestationOccurrenceImageDigest)
}

func getSignedTestOccurrenceAttestationPayload(
	t *testing.T, config *transport_tpg.Config,
	signingKey kms.BootstrappedKMS, rawPayload string) string {
	pbytes := []byte(rawPayload)
	ssum := sha512.Sum512(pbytes)
	hashed := base64.StdEncoding.EncodeToString(ssum[:])
	signed, err := kms.NewClient(config, config.UserAgent).Projects.Locations.KeyRings.CryptoKeys.
		CryptoKeyVersions.AsymmetricSign(
		fmt.Sprintf("%s/cryptoKeyVersions/1", signingKey.CryptoKey.Name),
		&cloudkms.AsymmetricSignRequest{
			Digest: &cloudkms.Digest{
				Sha512: hashed,
			},
		}).Do()
	if err != nil {
		t.Fatalf("Unable to sign attestation payload with KMS key: %s", err)
	}

	return signed.Signature
}

func TestAccContainerAnalysisOccurrence_basic(t *testing.T) {
	t.Parallel()
	randSuffix := acctest.RandString(t, 10)

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return
	}

	signKey := kms.BootstrapKMSKeyWithPurpose(t, "ASYMMETRIC_SIGN")
	payload := getTestOccurrenceAttestationPayload(t)
	signed := getSignedTestOccurrenceAttestationPayload(t, config, signKey, payload)
	params := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"key_ring":      tpgresource.GetResourceNameFromSelfLink(signKey.KeyRing.Name),
		"crypto_key":    tpgresource.GetResourceNameFromSelfLink(signKey.CryptoKey.Name),
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"signature":     base64.StdEncoding.EncodeToString([]byte(signed)),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisNoteDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurence_basic(params),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContainerAnalysisOccurrence_multipleSignatures(t *testing.T) {
	t.Parallel()
	randSuffix := acctest.RandString(t, 10)

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return
	}

	payload := getTestOccurrenceAttestationPayload(t)
	key1 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ASYMMETRIC_SIGN", "global", "tf-bootstrap-binauthz-key1")
	signature1 := getSignedTestOccurrenceAttestationPayload(t, config, key1, payload)

	key2 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ASYMMETRIC_SIGN", "global", "tf-bootstrap-binauthz-key2")
	signature2 := getSignedTestOccurrenceAttestationPayload(t, config, key2, payload)

	paramsMultipleSignatures := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"key_ring":      tpgresource.GetResourceNameFromSelfLink(key1.KeyRing.Name),
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"key1":          tpgresource.GetResourceNameFromSelfLink(key1.CryptoKey.Name),
		"signature1":    base64.StdEncoding.EncodeToString([]byte(signature1)),
		"key2":          tpgresource.GetResourceNameFromSelfLink(key2.CryptoKey.Name),
		"signature2":    base64.StdEncoding.EncodeToString([]byte(signature2)),
	}
	paramsSingle := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"key_ring":      tpgresource.GetResourceNameFromSelfLink(key1.KeyRing.Name),
		"crypto_key":    tpgresource.GetResourceNameFromSelfLink(key1.CryptoKey.Name),
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"signature":     base64.StdEncoding.EncodeToString([]byte(signature1)),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisNoteDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurence_multipleSignatures(paramsMultipleSignatures),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisOccurence_basic(paramsSingle),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContainerAnalysisOccurence_basic(params map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_binary_authorization_attestor" "attestor" {
  name = "test-attestor%{random_suffix}"
  attestation_authority_note {
    note_reference = google_container_analysis_note.note.name
    public_keys {
      id = data.google_kms_crypto_key_version.version.id
      pkix_public_key {
        public_key_pem      = data.google_kms_crypto_key_version.version.public_key[0].pem
        signature_algorithm = data.google_kms_crypto_key_version.version.public_key[0].algorithm
      }
    }
  }
}

resource "google_container_analysis_note" "note" {
  name = "test-attestor-note%{random_suffix}"
  attestation_authority {
    hint {
      human_readable_name = "Attestor Note"
    }
  }
}

data "google_kms_key_ring" "keyring" {
  name = "%{key_ring}"
  location = "global"
}

data "google_kms_crypto_key" "crypto-key" {
  name     = "%{crypto_key}"
  key_ring = data.google_kms_key_ring.keyring.id
}

data "google_kms_crypto_key_version" "version" {
  crypto_key = data.google_kms_crypto_key.crypto-key.id
}

resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name = google_container_analysis_note.note.id

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = data.google_kms_crypto_key_version.version.id
      signature = "%{signature}"
    }
  }
}
`, params)
}

func testAccContainerAnalysisOccurence_multipleSignatures(params map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_binary_authorization_attestor" "attestor" {
  name = "test-attestor%{random_suffix}"
  attestation_authority_note {
    note_reference = google_container_analysis_note.note.name
    public_keys {
      id = data.google_kms_crypto_key_version.version-key1.id
      pkix_public_key {
        public_key_pem      = data.google_kms_crypto_key_version.version-key1.public_key[0].pem
        signature_algorithm = data.google_kms_crypto_key_version.version-key1.public_key[0].algorithm
      }
    }

		public_keys {
      id = data.google_kms_crypto_key_version.version-key2.id
      pkix_public_key {
        public_key_pem      = data.google_kms_crypto_key_version.version-key2.public_key[0].pem
        signature_algorithm = data.google_kms_crypto_key_version.version-key2.public_key[0].algorithm
      }
    }
  }
}

resource "google_container_analysis_note" "note" {
  name = "test-attestor-note%{random_suffix}"
  attestation_authority {
    hint {
      human_readable_name = "Attestor Note"
    }
  }
}

data "google_kms_key_ring" "keyring" {
  name = "%{key_ring}"
  location = "global"
}

data "google_kms_crypto_key" "crypto-key1" {
  name     = "%{key1}"
  key_ring = data.google_kms_key_ring.keyring.id
}

data "google_kms_crypto_key" "crypto-key2" {
  name     = "%{key2}"
  key_ring = data.google_kms_key_ring.keyring.id
}

data "google_kms_crypto_key_version" "version-key1" {
  crypto_key = data.google_kms_crypto_key.crypto-key1.id
}

data "google_kms_crypto_key_version" "version-key2" {
  crypto_key = data.google_kms_crypto_key.crypto-key2.id
}

resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name = google_container_analysis_note.note.id

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = data.google_kms_crypto_key_version.version-key1.id
      signature = "%{signature1}"
    }

		signatures {
      public_key_id = data.google_kms_crypto_key_version.version-key2.id
      signature = "%{signature2}"
    }
  }
}
`, params)
}

func bootstrapContainerAnalysisBuildNote(t *testing.T) string {
	t.Helper()

	projectID := envvar.GetTestProjectFromEnv()
	noteId := "tf-bootstrap-build-note"
	noteName := fmt.Sprintf("projects/%s/notes/%s", projectID, noteId)

	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return noteName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	transport_tpg.MutexStore.Lock(noteName)
	defer transport_tpg.MutexStore.Unlock(noteName)

	baseUrl := transport_tpg.BaseUrl(containeranalysis.Product, config)
	getUrl := fmt.Sprintf("%s%s", baseUrl, noteName)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    getUrl,
		UserAgent: config.UserAgent,
		Headers:   make(http.Header),
	})
	if err == nil {
		return noteName
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Error checking bootstrapped Container Analysis build note %q: %s", noteName, err)
	}

	createUrl := fmt.Sprintf("%sprojects/%s/notes?noteId=%s", baseUrl, projectID, noteId)
	_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   projectID,
		RawURL:    createUrl,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"build": map[string]interface{}{
				"builderVersion": "builder-v1",
			},
		},
		Headers: make(http.Header),
	})
	if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
		t.Fatalf("Error creating bootstrapped Container Analysis build note %q: %s", noteName, err)
	}

	return noteName
}

func testAccCheckContainerAnalysisOccurrenceDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_container_analysis_occurrence" {
				continue
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}

			config := acctest.GoogleProviderConfig(t)

			url, err := tpgresource.ReplaceVarsForTest(config, rs, transport_tpg.BaseUrl(containeranalysis.Product, config)+"projects/{{project}}/occurrences/{{name}}")
			if err != nil {
				return err
			}

			billingProject := ""
			if config.BillingProject != "" {
				billingProject = config.BillingProject
			}

			_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				Project:   billingProject,
				RawURL:    url,
				UserAgent: config.UserAgent,
			})
			if err == nil {
				return fmt.Errorf("ContainerAnalysisOccurrence still exists at %s", url)
			}
		}

		return nil
	}
}

func TestAccContainerAnalysisOccurrence_buildProvenanceUpdate(t *testing.T) {
	t.Parallel()

	noteName := bootstrapContainerAnalysisBuildNote(t)
	if noteName == "" {
		return
	}

	randomSuffix := acctest.RandString(t, 10)
	context := map[string]interface{}{
		"random_suffix": randomSuffix,
		"note_name":     noteName,
		"image_url":     fmt.Sprintf("https://gcr.io/%s/tf-test-build-%s@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a", envvar.GetTestProjectFromEnv(), randomSuffix),
		"project_id":    envvar.GetTestProjectFromEnv(),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurrence_buildProvenanceFull(context),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisOccurrence_buildProvenanceUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisOccurrence_buildProvenanceUnsetRest(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisOccurrence_buildProvenanceUnsetFirst(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisOccurrence_buildProvenanceMinimal(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContainerAnalysisOccurrence_buildProvenanceFull(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name    = "%{note_name}"
  remediation  = "initial remediation"

  build {
    provenance {
      id              = "build-id-1-%{random_suffix}"
      project_id      = "%{project_id}"
      builder_version = "builder-v1"
      creator         = "builder1@example.com"
      logs_uri        = "https://example.com/logs/build-1"
      trigger_id      = "trigger-1"
      create_time     = "2026-01-01T00:00:00Z"
      start_time      = "2026-01-01T00:01:00Z"
      end_time        = "2026-01-01T00:02:00Z"
      build_options = {
        option_one = "value_one"
        option_two = "value_two"
      }

      commands {
        name     = "docker"
        args     = ["build", "-t", "img:v1", "."]
        dir      = "/workspace"
        env      = ["FOO=bar", "BAZ=qux"]
        id       = "step-1"
        wait_for = ["step-0"]
      }

      built_artifacts {
        checksum = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
        id       = "gcr.io/%{project_id}/image@sha256:1111111111111111111111111111111111111111111111111111111111111111"
        names    = ["gcr.io/%{project_id}/image:v1", "gcr.io/%{project_id}/image:latest"]
      }
    }
    provenance_bytes = "e30="
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildProvenanceUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name    = "%{note_name}"
  remediation  = "updated remediation"

  build {
    provenance {
      id              = "build-id-2-%{random_suffix}"
      project_id      = "updated-project-%{random_suffix}"
      builder_version = "builder-v2"
      creator         = "builder2@example.com"
      logs_uri        = "https://example.com/logs/build-2"
      trigger_id      = "trigger-2"
      create_time     = "2026-02-01T00:00:00Z"
      start_time      = "2026-02-01T00:01:00Z"
      end_time        = "2026-02-01T00:02:00Z"
      build_options = {
        option_three = "value_three"
      }

      commands {
        name     = "make"
        args     = ["build", "--release"]
        dir      = "/src"
        env      = ["MODE=release"]
        id       = "step-2"
        wait_for = ["step-1"]
      }

      built_artifacts {
        checksum = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
        id       = "gcr.io/%{project_id}/image@sha256:2222222222222222222222222222222222222222222222222222222222222222"
        names    = ["gcr.io/%{project_id}/image:v2"]
      }
    }
    provenance_bytes = "eyJ2ZXJzaW9uIjoyfQ=="
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildProvenanceUnsetRest(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-id-2-%{random_suffix}"

      commands {
        name = "make"
      }

      built_artifacts {
        id = "gcr.io/%{project_id}/image@sha256:2222222222222222222222222222222222222222222222222222222222222222"
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildProvenanceUnsetFirst(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-id-2-%{random_suffix}"

      built_artifacts {
        checksum = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildProvenanceMinimal(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-id-2-%{random_suffix}"
    }
  }
}
`, context)
}
