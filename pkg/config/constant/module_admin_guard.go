package constant

// ModuleAdminGuardHeights maps a chain ID to the height from which asset-ft rejects module accounts as
// token admin and stops paying the send commission to a module account admin.
// A chain without an entry keeps the tagged-release behavior, so nodes can switch binaries before the height.
// It is a var only so tests can set it, never mutated at runtime.
var ModuleAdminGuardHeights = map[ChainID]int64{
	// Mainnet activation: block 94_150_000 (~2026-11-16 09:40 UTC at 0.7046 s/block).
	ChainIDMain: 94_150_000,
	// Testnet activation: block 110_790_000 (~2026-11-09 09:44 UTC at 0.6801 s/block).
	ChainIDTest: 110_790_000,
	// znet and the integration tests run as devnet.
	ChainIDDev: 0,
}

// IsModuleAdminGuardActive reports whether the module admin guard applies on chainID at blockHeight.
func IsModuleAdminGuardActive(chainID string, blockHeight int64) bool {
	height, ok := ModuleAdminGuardHeights[ChainID(chainID)]
	return ok && blockHeight >= height
}
