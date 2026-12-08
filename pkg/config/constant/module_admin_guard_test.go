package constant_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tokenize-x/tx-chain/v8/pkg/config/constant"
)

func TestIsModuleAdminGuardActive(t *testing.T) {
	// devnet (znet) runs the guard from genesis.
	require.True(t, constant.IsModuleAdminGuardActive(string(constant.ChainIDDev), 0))
	// mainnet activates at its configured height.
	require.False(t, constant.IsModuleAdminGuardActive(string(constant.ChainIDMain), 94_149_999))
	require.True(t, constant.IsModuleAdminGuardActive(string(constant.ChainIDMain), 94_150_000))
	// testnet activates at its configured height.
	require.False(t, constant.IsModuleAdminGuardActive(string(constant.ChainIDTest), 111_175_999))
	require.True(t, constant.IsModuleAdminGuardActive(string(constant.ChainIDTest), 111_176_000))
	// A chain without a configured height keeps the tagged-release behavior.
	require.False(t, constant.IsModuleAdminGuardActive("unknown-chain", 1_000_000_000))
}
