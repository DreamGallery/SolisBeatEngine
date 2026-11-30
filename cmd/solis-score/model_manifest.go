package main

import "solis-live-scoring/engine"

// runtimeModelSourceHashes returns the static SHA-256 manifest of the public
// core engine and CLI source files without embedding raw source bytes.
func runtimeModelSourceHashes() map[string]string {
	hashes := engine.CoreModelSourceSHA256()
	hashes["cmd/solis-score/battle.go"] = "a500e1df7ddd3041f00c1524c1e21f01767fcb61c0ef795a2a1424452d79b33c"
	hashes["cmd/solis-score/client_skill_rate.go"] = "505ff435f5c3e62de1dcd6f88eb91901f1e9822dead22595fa7e23cb2cffa62b"
	hashes["cmd/solis-score/main.go"] = "c0d6a73e0f779b9b995e3ab916cb505787ff0cd850ae1e031d6edfe7b336eecf"
	hashes["cmd/solis-score/solo.go"] = "2b33c92918e69c794726e7a0a8bf3c319eb8ef1c38f452953a61110a37e78894"
	return hashes
}
