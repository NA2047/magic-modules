package containeranalysis_test

import (
	"encoding/base64"
	"fmt"
	"io/ioutil"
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

	"crypto/sha512"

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
	projectID := envvar.GetTestProjectFromEnv()
	noteID := "tf-bootstrap-build-note"
	noteName := fmt.Sprintf("projects/%s/notes/%s", projectID, noteID)

	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return noteName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	baseURL := transport_tpg.BaseUrl(containeranalysis.Product, config)
	getURL := fmt.Sprintf("%s%s", baseURL, noteName)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    getURL,
		UserAgent: config.UserAgent,
	})
	if err == nil {
		return noteName
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Error checking bootstrap ContainerAnalysis BUILD note %s: %s", noteName, err)
	}

	createURL := fmt.Sprintf("%sprojects/%s/notes?noteId=%s", baseURL, projectID, noteID)
	body := map[string]interface{}{
		"build": map[string]interface{}{
			"builderVersion": "builder-v1",
		},
	}
	_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   projectID,
		RawURL:    createURL,
		UserAgent: config.UserAgent,
		Body:      body,
	})
	if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
		t.Fatalf("Error creating bootstrap ContainerAnalysis BUILD note %s: %s", noteName, err)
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

func TestAccContainerAnalysisOccurrence_buildSourceProvenanceContextUpdate(t *testing.T) {
	t.Parallel()

	noteName := bootstrapContainerAnalysisBuildNote(t)
	if noteName == "" {
		return
	}

	hashTypeUpdated := "SHA512"
	if strings.Contains(containeranalysis.Product.BaseUrl, "/v1beta1/") {
		hashTypeUpdated = "SHA256"
	}

	context := map[string]interface{}{
		"random_suffix":     acctest.RandString(t, 10),
		"note_name":         noteName,
		"hash_type_updated": hashTypeUpdated,
	}

	updatePlanCheck := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
		},
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep1(context),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep2(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep3(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep4(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep5(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep6(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep7(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep8(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep9(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep10(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep11(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep12(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep13(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep14(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep15(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep16(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep17(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep18(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep19(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep20(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep21(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep22(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-1-%{random_suffix}"
      source_provenance {
        artifact_storage_source_uri = "gs://source-bucket-1/archive.tar.gz"
        file_hashes {
          file_path = "src/main.go"
          file_hash {
            type  = "SHA256"
            value = "YWJjMTIz"
          }
        }
        context {
          labels = {
            env  = "dev"
            team = "core"
          }
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "source-project-1"
                repo_name  = "source-repo-1"
              }
            }
            revision_id = "rev-cloud-1"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        artifact_storage_source_uri = "gs://source-bucket-2/archive.tar.gz"
        file_hashes {
          file_path = "src/app.go"
          file_hash {
            type  = "%{hash_type_updated}"
            value = "ZGVmNDU2"
          }
        }
        context {
          labels = {
            env = "prod"
          }
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "source-project-2"
                repo_name  = "source-repo-2"
              }
            }
            revision_id = "rev-cloud-2"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep3(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "source-project-2"
              }
            }
            alias_context {
              kind = "FIXED"
              name = "v1.0.0"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep4(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          cloud_repo {
            repo_id {
              project_repo_id {
                repo_name = "only-repo"
              }
            }
            alias_context {
              kind = "MOVABLE"
              name = "main"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep5(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          cloud_repo {
            repo_id {
              uid = "repo-uid-1"
            }
            alias_context {
              name = "main"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep6(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          cloud_repo {
            repo_id {
              uid = "repo-uid-2"
            }
            alias_context {
              kind = "OTHER"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep7(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "source-project-3"
              }
            }
            revision_id = "rev-cloud-3"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep8(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          cloud_repo {
            revision_id = "rev-cloud-3"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep9(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          gerrit {
            host_uri       = "https://gerrit-1.example.com"
            gerrit_project = "org/project-1"
            revision_id    = "gerrit-rev-1"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep10(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          gerrit {
            host_uri       = "https://gerrit-2.example.com"
            gerrit_project = "org/project-2"
            revision_id    = "gerrit-rev-2"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep11(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          gerrit {
            gerrit_project = "org/project-2"
            alias_context {
              kind = "FIXED"
              name = "release-1"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep12(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          gerrit {
            host_uri = "https://gerrit-2.example.com"
            alias_context {
              kind = "MOVABLE"
              name = "release-2"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep13(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          gerrit {
            host_uri = "https://gerrit-2.example.com"
            alias_context {
              name = "release-2"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep14(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          gerrit {
            host_uri = "https://gerrit-2.example.com"
            alias_context {
              kind = "OTHER"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep15(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          gerrit {
            host_uri = "https://gerrit-2.example.com"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep16(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          git {
            url         = "https://github.com/example/repo-1.git"
            revision_id = "git-rev-1"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep17(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          git {
            url         = "https://github.com/example/repo-2.git"
            revision_id = "git-rev-2"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep18(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          git {
            revision_id = "git-rev-2"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep19(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          git {
            url = "https://github.com/example/repo-2.git"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep20(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        context {
          labels = {
            stage = "cleanup"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep21(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
      source_provenance {
        artifact_storage_source_uri = "gs://source-bucket-final/archive.tar.gz"
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceContextStep22(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-ctx-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-ctx-2-%{random_suffix}"
    }
  }
}
`, context)
}

func TestAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsUpdate(t *testing.T) {
	t.Parallel()

	noteName := bootstrapContainerAnalysisBuildNote(t)
	if noteName == "" {
		return
	}

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"note_name":     noteName,
	}

	updatePlanCheck := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
		},
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep1(context),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep2(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep3(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep4(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep5(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep6(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep7(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep8(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep9(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep10(context),
				ConfigPlanChecks: updatePlanCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          labels = {
            role = "primary"
          }
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "add-proj-1"
                repo_name  = "add-repo-1"
              }
            }
            revision_id = "add-cloud-rev-1"
          }
        }
        additional_contexts {
          gerrit {
            host_uri       = "https://gerrit-add-1.example.com"
            gerrit_project = "add/proj-1"
            revision_id    = "add-gerrit-rev-1"
          }
        }
        additional_contexts {
          git {
            url         = "https://github.com/example/add-1.git"
            revision_id = "add-git-rev-1"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          labels = {
            role = "secondary"
          }
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "add-proj-2"
                repo_name  = "add-repo-2"
              }
            }
            revision_id = "add-cloud-rev-2"
          }
        }
        additional_contexts {
          gerrit {
            host_uri       = "https://gerrit-add-2.example.com"
            gerrit_project = "add/proj-2"
            revision_id    = "add-gerrit-rev-2"
          }
        }
        additional_contexts {
          git {
            url         = "https://github.com/example/add-2.git"
            revision_id = "add-git-rev-2"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep3(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "add-proj-2"
              }
            }
            alias_context {
              kind = "FIXED"
              name = "tag-1"
            }
          }
        }
        additional_contexts {
          gerrit {
            gerrit_project = "add/proj-2"
            alias_context {
              kind = "FIXED"
              name = "g-tag-1"
            }
          }
        }
        additional_contexts {
          git {
            revision_id = "add-git-rev-2"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep4(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          cloud_repo {
            repo_id {
              project_repo_id {
                repo_name = "add-only-repo"
              }
            }
            alias_context {
              kind = "MOVABLE"
              name = "branch-2"
            }
          }
        }
        additional_contexts {
          gerrit {
            host_uri = "https://gerrit-add-2.example.com"
            alias_context {
              kind = "MOVABLE"
              name = "g-branch-2"
            }
          }
        }
        additional_contexts {
          git {
            url = "https://github.com/example/add-2.git"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep5(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          cloud_repo {
            repo_id {
              uid = "add-uid-1"
            }
            alias_context {
              name = "branch-2"
            }
          }
        }
        additional_contexts {
          gerrit {
            host_uri = "https://gerrit-add-2.example.com"
            alias_context {
              name = "g-branch-2"
            }
          }
        }
        additional_contexts {
          labels = {
            only = "git-unset"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep6(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          cloud_repo {
            repo_id {
              uid = "add-uid-2"
            }
            alias_context {
              kind = "OTHER"
            }
          }
        }
        additional_contexts {
          gerrit {
            host_uri = "https://gerrit-add-2.example.com"
            alias_context {
              kind = "OTHER"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep7(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          cloud_repo {
            repo_id {
              project_repo_id {
                project_id = "add-proj-3"
              }
            }
            revision_id = "add-cloud-rev-3"
          }
        }
        additional_contexts {
          gerrit {
            host_uri = "https://gerrit-add-2.example.com"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep8(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          cloud_repo {
            revision_id = "add-cloud-rev-3"
          }
        }
        additional_contexts {
          labels = {
            only = "gerrit-unset"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep9(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        additional_contexts {
          labels = {
            only = "cloud-repo-unset"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildSourceProvenanceAdditionalContextsStep10(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/cloud-marketplace/google/ubuntu1804@sha256:build-add-%{random_suffix}"
  note_name    = "%{note_name}"

  build {
    provenance {
      id = "build-add-%{random_suffix}"
      source_provenance {
        artifact_storage_source_uri = "gs://source-bucket-add/archive.tar.gz"
      }
    }
  }
}
`, context)
}
