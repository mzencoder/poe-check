package release

import (
	"crypto/ed25519"
	"encoding/hex"
)

func PublicKey() ed25519.PublicKey {
	key, _ := hex.DecodeString("6daded270b754ed6663d939704c44629b1e1ffd2bcfb2876a1ce93ccb7e1e5aa")
	return key
}
