package ecl

import "testing"

func TestComputeKeypairV2PrivateKeyIsSensitive(t *testing.T) {
	s := resourceComputeKeypairV2().Schema["private_key"]
	if !s.Computed || !s.Sensitive {
		t.Error("private_key must be Computed and Sensitive")
	}
}
