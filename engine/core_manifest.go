package engine

// CoreModelVersion identifies the public SolisBeatEngine Go core schema.
const CoreModelVersion = "solis-beat-engine-core-v1"

const coreEngineTreeSHA256 = "95ae83204c1c648689fc30fe4ee8c164dc1506fa44a42232b4feaa05f137cc2f"

// CoreEngineTreeSHA256 returns the canonical SHA-256 over the sorted public
// core scoring Go source files in engine/ (excluding this manifest and tests).
func CoreEngineTreeSHA256() string {
	return coreEngineTreeSHA256
}

// CoreModelSourceSHA256 returns a fresh map of SHA-256 digests for the public
// core engine source files without embedding raw Go source code into binaries.
func CoreModelSourceSHA256() map[string]string {
	return map[string]string{
		"engine/attributes.go": "86763c161571222faba59934651b2c5faeac910cf07cdb7bf44aa70c8ccdfd71",
		"engine/audience.go": "e2cf2f9416ca795118d5e9ccb89cfad18ece47d2d5ad1c2e7a2749890be8a5b4",
		"engine/battle_engine.go": "92129bca4dbacff316e3b66c7bef136ac3ec9904711f47dec51b150b70f86ce0",
		"engine/client_skill_rate.go": "46ba641ff8963048614c6035bbff2ecbbec8250bd3230ed5154088d3c88497a0",
		"engine/company.go": "1e44994bca196f114bbaf7f1bac1ee23e26e15ce040b835a669f7b9ef299c5b7",
		"engine/errors.go": "44a329204592becf61ee00067ac14756f6106ea4ebd0a1bf5ce46d2c7ca240ec",
		"engine/master_types.go": "8043ba63f1ce3c8eac94679b70e1e7125cea0ea1a324114f7b468ea6b7791c55",
		"engine/models.go": "6225a05cf57e17fee7ceae72c203ec76228a8c09baa9ac9dee406f8d090de947",
		"engine/parameters.go": "7df016a73edd328872f675cce40106a121fd6c32f94a6961a24090f6559823fb",
		"engine/score_math.go": "3261709dcd1afdf7a9c70d9e3e886da49fa0a4b0b7ff41dc52330a8769ca340c",
		"engine/solo_engine.go": "3dba51c4b1658a3325094b868664a18d5bb5f0b32e3b50189434e7d57f840f45",
		"engine/solo_master.go": "b6cc91c3aa1846f4b272d0564488b32a4b394b31e5bc67f0287e103c1b1b8878",
		"engine/solo_targets_triggers.go": "d504155f5200954462bff713f4734b278a21ceae67918f9a83e13d403d9c10da",
	}
}
