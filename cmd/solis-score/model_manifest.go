package main

import "solis-live-scoring/engine"

// runtimeModelSourceHashes returns the static SHA-256 manifest of the public
// core engine and CLI source files without embedding raw source bytes.
func runtimeModelSourceHashes() map[string]string {
	hashes := engine.CoreModelSourceSHA256()
	hashes["cmd/solis-score/battle.go"] = "eb55b60110d78984306a896e9b516cf187dcfbb419165960dcae8e45f5168dda"
	hashes["cmd/solis-score/client_skill_rate.go"] = "505ff435f5c3e62de1dcd6f88eb91901f1e9822dead22595fa7e23cb2cffa62b"
	hashes["cmd/solis-score/main.go"] = "c0d6a73e0f779b9b995e3ab916cb505787ff0cd850ae1e031d6edfe7b336eecf"
	hashes["cmd/solis-score/solo.go"] = "1993068747fdb3f82c86cb0897d867816cd74dcd46d50465fe2dce9c1cd4739d"
	return hashes
}
