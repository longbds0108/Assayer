package verify

import "testing"

// The same vectors are checked on chain in gno/r/assayer3/board
// (TestHashVectors), so the CLI and the board agree byte for byte.
func TestCommitVectors(t *testing.T) {
	c := Canonical("64,92,61,11,89", "AddPost|O(n)|400|759381|1825|538", "AS-G04|high|board.gno|56")
	salt := "abababababababababababababababab"
	addr := "g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex"
	got := map[string]string{
		"commit":      Commit(salt, c),
		"attestation": Attestation(c, addr),
		"hash":        Hash("64,92,61,11,89", "AddPost|O(n)|400|759381|1825|538", "AS-G04|high|board.gno|56"),
	}
	want := map[string]string{
		"commit":      "42fba8a2c79c47ec5c14f02675eb18d94358cd57524e676f815eb8664928f1c0",
		"attestation": "fd1ca3a1717a54c5ce2be80ab08c1699b23505d48ed754e6eaea0caca21529ea",
		"hash":        "53f6e876a240f857e62a4b7470e2428c9f1ea5b53307b0fa1c4069b4cf7009ff",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %s, want %s", k, got[k], v)
		}
	}
	if got["hash"] != sha(c) {
		t.Fatal("Hash and Canonical disagree")
	}
}
