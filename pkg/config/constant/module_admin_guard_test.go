package constant_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tokenize-x/tx-chain/v8/pkg/config/constant"
)

func TestIsModuleAdminGuardActive(t *testing.T) {
	// devnet (znet) runs the guard from genesis.
	require.True(t, constant.IsModuleAdminGuardActive(string(constant.ChainIDDev), 0))
	// A chain without a configured height keeps the tagged-release behavior.
	require.False(t, constant.IsModuleAdminGuardActive("unknown-chain", 1_000_000_000))
}
