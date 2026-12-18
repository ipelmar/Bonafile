package chain

import (
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

func TestRebaseCalldata(t *testing.T) {
	args, err := rebaseArguments("Demo@dev", "Demo", "Plan", []string{"D", "E"}, []string{"A", "C", "F"}, []string{"A", "B"})
	if err != nil {
		t.Fatal(err)
	}
	// Generated independently with ethers.Interface.encodeFunctionData.
	const expected = "0x20dc0e0c54ccc9ca98338c0b5fcea58449d469800a85d1764d13c23c7e12139f"
	if got := crypto.Keccak256Hash(functionSelector(rebaseSignature), args).Hex(); got != expected {
		t.Fatalf("rebase transaction differs from ethers: %s", got)
	}
}
