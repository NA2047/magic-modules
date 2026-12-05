package apihub

import (
	"testing"
)

func TestUnitApihubSpec_isApihubSpecSourceSwitch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		oldURI   string
		newURI   string
		newKnown bool
		want     bool
	}{
		{name: "contents to source_uri", oldURI: "", newURI: "https://example.com/spec.yaml", newKnown: true, want: true},
		{name: "source_uri to contents", oldURI: "https://example.com/spec.yaml", newURI: "", newKnown: true, want: true},
		{name: "source_uri updated in place", oldURI: "https://example.com/v1.yaml", newURI: "https://example.com/v2.yaml", newKnown: true, want: false},
		{name: "source_uri unchanged", oldURI: "https://example.com/v1.yaml", newURI: "https://example.com/v1.yaml", newKnown: true, want: false},
		{name: "contents updated in place", oldURI: "", newURI: "", newKnown: true, want: false},
		{name: "contents to unknown computed source_uri", oldURI: "", newURI: "", newKnown: false, want: true},
		{name: "source_uri updated to unknown computed source_uri", oldURI: "https://example.com/v1.yaml", newURI: "", newKnown: false, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isApihubSpecSourceSwitch(tc.oldURI, tc.newURI, tc.newKnown); got != tc.want {
				t.Errorf("isApihubSpecSourceSwitch(%q, %q, %v) = %v, want %v", tc.oldURI, tc.newURI, tc.newKnown, got, tc.want)
			}
		})
	}
}
