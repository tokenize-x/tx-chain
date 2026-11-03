package constant

// ModuleAdminGuardHeights maps a chain ID to the height from which asset-ft rejects module accounts as
// token admin and stops paying the send commission to a module account admin.
// A chain without an entry keeps the tagged-release behavior, so nodes can switch binaries before the height.
// Add the mainnet activation height before tagging the emergency release.
// It is a var only so tests can set it, never mutated at runtime.
var ModuleAdminGuardHeights = map[ChainID]int64{
	ChainIDDev: 0,
}

// IsModuleAdminGuardActive reports whether the module admin guard applies on chainID at blockHeight.
func IsModuleAdminGuardActive(chainID string, blockHeight int64) bool {
	height, ok := ModuleAdminGuardHeights[ChainID(chainID)]
	return ok && blockHeight >= height
}
