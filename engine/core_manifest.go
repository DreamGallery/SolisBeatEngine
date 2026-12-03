package engine

// CoreModelVersion identifies the public SolisBeatEngine Go core schema.
const CoreModelVersion = "solis-beat-engine-core-v1"

const coreEngineTreeSHA256 = "1f896147603c2411d1fb6718ea4e2b9d578c1ab66feb3d1735fadeb628d703b8"

// CoreEngineTreeSHA256 returns the canonical SHA-256 over the sorted public
// core scoring Go source files in engine/ (excluding this manifest and tests).
func CoreEngineTreeSHA256() string {
	return coreEngineTreeSHA256
}

// CoreModelSourceSHA256 returns a fresh map of SHA-256 digests for the public
// core engine source files without embedding raw Go source code into binaries.
func CoreModelSourceSHA256() map[string]string {
	return map[string]string{
		"engine/attributes.go": "757d8b8e94d9cb73e0076ac7f63cd87c4dc5325d0569bd53a539bfb482f67694",
		"engine/audience.go": "e2cf2f9416ca795118d5e9ccb89cfad18ece47d2d5ad1c2e7a2749890be8a5b4",
		"engine/battle_engine.go": "4ceb0b56fc33979c268fab3c364f9ee1bc488467e8db36538ce5bf9bf8a5291c",
		"engine/client_skill_rate.go": "46ba641ff8963048614c6035bbff2ecbbec8250bd3230ed5154088d3c88497a0",
		"engine/company.go": "1e44994bca196f114bbaf7f1bac1ee23e26e15ce040b835a669f7b9ef299c5b7",
		"engine/errors.go": "44a329204592becf61ee00067ac14756f6106ea4ebd0a1bf5ce46d2c7ca240ec",
		"engine/master_types.go": "8043ba63f1ce3c8eac94679b70e1e7125cea0ea1a324114f7b468ea6b7791c55",
		"engine/models.go": "9e51f1641bba24cd1a032e21fc164f93a401508f173af267f2487a88afbfd617",
		"engine/parameters.go": "7df016a73edd328872f675cce40106a121fd6c32f94a6961a24090f6559823fb",
		"engine/score_math.go": "3261709dcd1afdf7a9c70d9e3e886da49fa0a4b0b7ff41dc52330a8769ca340c",
		"engine/solo_engine.go": "7c17f2d5770ac94faa520e28c32ed90f756182db6d76ccbc3a00fa9f9e8dc27e",
		"engine/solo_master.go": "bbf2a72ea20aa79a291a89a742d71db0d6e98ded0127ce1ef0c115c561b3536d",
		"engine/solo_targets_triggers.go": "d2f621a21617dab551d30a8acc13f349b1e96570fc623aa717d2696ebce0e1ec",
	}
}
