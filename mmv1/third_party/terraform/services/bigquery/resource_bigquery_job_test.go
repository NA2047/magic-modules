package bigquery_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/bigquery"
)

func TestAccBigQueryJob_withLocation(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"location":      "asia-northeast1",
	}

	// Need to construct the import ID manually since the state ID will not contain the location
	importID := fmt.Sprintf("projects/%s/jobs/tf_test_job_query%s/location/%s", envvar.GetTestProjectFromEnv(), context["random_suffix"], context["location"])

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBigQueryJob_withLocation(context),
			},
			{
				ResourceName:            "google_bigquery_job.job",
				ImportStateId:           importID,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "status.0.state", "labels", "terraform_labels"},
			},
		},
	})
}

func testAccBigQueryJob_withLocation(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigquery_table" "foo" {
  deletion_protection = false
  dataset_id = google_bigquery_dataset.bar.dataset_id
  table_id   = "tf_test_job_query%{random_suffix}_table"
}

resource "google_bigquery_dataset" "bar" {
  dataset_id                  = "tf_test_job_query%{random_suffix}_dataset"
  friendly_name               = "test"
  description                 = "This is a test description"
  location                    = "%{location}"
}

resource "google_bigquery_job" "job" {
  job_id     = "tf_test_job_query%{random_suffix}"

  labels = {
    "example-label" ="example-value"
  }

  query {
    query = "SELECT state FROM [lookerdata:cdc.project_tycho_reports]"

    destination_table {
      project_id = google_bigquery_table.foo.project
      dataset_id = google_bigquery_table.foo.dataset_id
      table_id   = google_bigquery_table.foo.table_id
    }

    allow_large_results = true
    flatten_results = true

    script_options {
      key_result_statement = "LAST"
    }
  }

  location = "%{location}"
}
`, context)
}

func TestAccBigQueryJob_validationErrors(t *testing.T) {
	t.Parallel()
	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"project":       envvar.GetTestProjectFromEnv(),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBigQueryJob_missingProjectId(context),
				ExpectError: regexp.MustCompile(
					`(?s)Invalid BigQuery job destination_table configuration\. You must either:.*Missing or empty projectId`,
				),
			},
			{
				Config: testAccBigQueryJob_missingDatasetId(context),
				ExpectError: regexp.MustCompile(
					`(?s)Invalid BigQuery job destination_table configuration\. You must either:.*Missing or empty datasetId`,
				),
			},
		},
	})
}

func testAccBigQueryJob_missingProjectId(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigquery_job" "job" {
  job_id     = "tf-test-job-%{random_suffix}"

  query {
    query = "SELECT state FROM [lookerdata:cdc.project_tycho_reports]"
    destination_table {
      dataset_id = "example_dataset"
      table_id   = "example_table"
      # project_id intentionally omitted
    }
  }
}
`, context)
}

func testAccBigQueryJob_missingDatasetId(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigquery_job" "job" {
  job_id     = "tf-test-job-%{random_suffix}"

  query {
    query = "SELECT state FROM [lookerdata:cdc.project_tycho_reports]"
    destination_table {
      project_id = "%{project}"
      table_id   = "example_table"
      # dataset_id intentionally omitted
    }
  }
}
`, context)
}

func TestAccBigQueryJob_queryTableDefinitionsBigtableUnset(t *testing.T) {
	// bigtable instance does not use the shared HTTP client, this test creates an instance
	acctest.SkipIfVcr(t)
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBigQueryJob_queryTableDefinitionsBigtableUnsetJson(context),
			},
			{
				ResourceName:            "google_bigquery_job.job",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "status.0.state"},
			},
			{
				Config: testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBare(context),
			},
			{
				ResourceName:            "google_bigquery_job.job",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "status.0.state"},
			},
			{
				Config: testAccBigQueryJob_queryTableDefinitionsBigtableUnsetOptsMinimal(context),
			},
			{
				ResourceName:            "google_bigquery_job.job",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "status.0.state"},
			},
			{
				Config: testAccBigQueryJob_queryTableDefinitionsBigtableUnsetColStrMinimal(context),
			},
			{
				ResourceName:            "google_bigquery_job.job",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "status.0.state"},
			},
			{
				Config: testAccBigQueryJob_queryTableDefinitionsBigtableUnsetColEncMinimal(context),
			},
			{
				ResourceName:            "google_bigquery_job.job",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "status.0.state"},
			},
		},
	})
}

func testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBase(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigtable_instance" "instance" {
  name = "tf-test-bt-inst-u%{random_suffix}"

  cluster {
    cluster_id   = "cluster-1"
    zone         = "us-central1-b"
    num_nodes    = 1
    storage_type = "HDD"
  }

  deletion_protection = false
}

resource "google_bigtable_table" "table" {
  name          = "tf-test-bt-table-u%{random_suffix}"
  instance_name = google_bigtable_instance.instance.name

  column_family {
    family = "cf1"
  }

  column_family {
    family = "cf2"
  }
}
`, context)
}

func testAccBigQueryJob_queryTableDefinitionsBigtableUnsetJson(context map[string]interface{}) string {
	return testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBase(context) + acctest.Nprintf(`
resource "google_bigquery_job" "job" {
  job_id = "tf_test_job_query_bt_unset%{random_suffix}_json"

  query {
    query             = "SELECT COUNT(*) FROM ext_bt_json"
    use_legacy_sql    = false
    write_disposition = "WRITE_TRUNCATE"

    table_definitions {
      table_id      = "ext_bt_json"
      source_format = "BIGTABLE"
      source_uris = [
        "https://googleapis.com/bigtable/${google_bigtable_table.table.id}",
      ]

      bigtable_options {
        ignore_unspecified_column_families = false
        read_rowkey_as_string              = false
        output_column_families_as_json     = true
      }
    }
  }
}
`, context)
}

func testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBare(context map[string]interface{}) string {
	return testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBase(context) + acctest.Nprintf(`
resource "google_bigquery_job" "job" {
  job_id = "tf_test_job_query_bt_unset%{random_suffix}_bare"

  query {
    query             = "SELECT COUNT(*) FROM ext_bt_bare"
    use_legacy_sql    = false
    write_disposition = "WRITE_TRUNCATE"

    table_definitions {
      table_id      = "ext_bt_bare"
      source_format = "BIGTABLE"
      source_uris = [
        "https://googleapis.com/bigtable/${google_bigtable_table.table.id}",
      ]
    }
  }
}
`, context)
}

func testAccBigQueryJob_queryTableDefinitionsBigtableUnsetOptsMinimal(context map[string]interface{}) string {
	return testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBase(context) + acctest.Nprintf(`
resource "google_bigquery_job" "job" {
  job_id = "tf_test_job_query_bt_unset%{random_suffix}_opts_min"

  query {
    query             = "SELECT COUNT(*) FROM ext_bt_opts_minimal"
    use_legacy_sql    = false
    write_disposition = "WRITE_TRUNCATE"

    table_definitions {
      table_id      = "ext_bt_opts_minimal"
      source_format = "BIGTABLE"
      source_uris = [
        "https://googleapis.com/bigtable/${google_bigtable_table.table.id}",
      ]

      bigtable_options {
        column_families {
          family_id = "cf1"
        }
      }
    }
  }
}
`, context)
}

func testAccBigQueryJob_queryTableDefinitionsBigtableUnsetColStrMinimal(context map[string]interface{}) string {
	return testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBase(context) + acctest.Nprintf(`
resource "google_bigquery_job" "job" {
  job_id = "tf_test_job_query_bt_unset%{random_suffix}_col_str"

  query {
    query             = "SELECT COUNT(*) FROM ext_bt_col_str"
    use_legacy_sql    = false
    write_disposition = "WRITE_TRUNCATE"

    table_definitions {
      table_id      = "ext_bt_col_str"
      source_format = "BIGTABLE"
      source_uris = [
        "https://googleapis.com/bigtable/${google_bigtable_table.table.id}",
      ]

      bigtable_options {
        column_families {
          family_id = "cf2"

          columns {
            qualifier_string = "col_minimal"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccBigQueryJob_queryTableDefinitionsBigtableUnsetColEncMinimal(context map[string]interface{}) string {
	return testAccBigQueryJob_queryTableDefinitionsBigtableUnsetBase(context) + acctest.Nprintf(`
resource "google_bigquery_job" "job" {
  job_id = "tf_test_job_query_bt_unset%{random_suffix}_col_enc"

  query {
    query             = "SELECT COUNT(*) FROM ext_bt_col_enc"
    use_legacy_sql    = false
    write_disposition = "WRITE_TRUNCATE"

    table_definitions {
      table_id      = "ext_bt_col_enc"
      source_format = "BIGTABLE"
      source_uris = [
        "https://googleapis.com/bigtable/${google_bigtable_table.table.id}",
      ]

      bigtable_options {
        column_families {
          family_id = "cf2"

          columns {
            qualifier_encoded = "Y29sX2J5dGVz"
          }
        }
      }
    }
  }
}
`, context)
}
