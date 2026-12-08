package keeper_test

import (
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	cosmoserrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tokenize-x/tx-chain/v8/pkg/config/constant"
	"github.com/tokenize-x/tx-chain/v8/testutil/simapp"
	"github.com/tokenize-x/tx-chain/v8/x/asset/ft/types"
)

// TestKeeper_TransferAdmin_BlockedAddress checks that no module account can become the admin of a token.
func TestKeeper_TransferAdmin_BlockedAddress(t *testing.T) {
	withModuleAdminGuard(t, 0)
	testApp := simapp.New()
	ctx := testApp.NewContextLegacy(false, tmproto.Header{})
	ftKeeper := testApp.AssetFTKeeper

	issuer := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
	denom, err := ftKeeper.Issue(ctx, types.IssueSettings{
		Issuer:             issuer,
		Symbol:             "DEF",
		Subunit:            "def",
		Precision:          6,
		InitialAmount:      sdkmath.NewInt(1000),
		Features:           []types.Feature{types.Feature_whitelisting, types.Feature_freezing},
		SendCommissionRate: sdkmath.LegacyMustNewDecFromStr("0.5"),
	})
	require.NoError(t, err)

	moduleAddrs := testApp.ModuleAccountAddrs()
	require.NotEmpty(t, moduleAddrs)
	for addr := range moduleAddrs {
		err := ftKeeper.TransferAdmin(ctx, issuer, sdk.MustAccAddressFromBech32(addr), denom)
		require.ErrorIs(t, err, cosmoserrors.ErrUnauthorized, addr)

		def, err := ftKeeper.GetDefinition(ctx, denom)
		require.NoError(t, err)
		require.Equal(t, issuer.String(), def.Admin, addr)
	}
}

// TestKeeper_SendCommission_BlockedAdmin checks that a token whose admin is already a module account
// keeps transferring, and that the commission never reaches the module account.
func TestKeeper_SendCommission_BlockedAdmin(t *testing.T) {
	withModuleAdminGuard(t, 0)
	for addr := range simapp.New().ModuleAccountAddrs() {
		t.Run(addr, func(t *testing.T) {
			requireT := require.New(t)
			testApp := simapp.New()
			ctx := testApp.NewContextLegacy(false, tmproto.Header{})
			ftKeeper := testApp.AssetFTKeeper
			bankKeeper := testApp.BankKeeper

			issuer := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
			denom, err := ftKeeper.Issue(ctx, types.IssueSettings{
				Issuer:             issuer,
				Symbol:             "DEF",
				Subunit:            "def",
				Precision:          6,
				InitialAmount:      sdkmath.NewInt(1000),
				SendCommissionRate: sdkmath.LegacyMustNewDecFromStr("0.5"),
			})
			requireT.NoError(err)

			holderA := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
			holderB := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
			requireT.NoError(bankKeeper.SendCoins(ctx, issuer, holderA, sdk.NewCoins(sdk.NewInt64Coin(denom, 1000))))

			moduleAddr := sdk.MustAccAddressFromBech32(addr)
			setAdmin(t, testApp, ctx, denom, moduleAddr)

			requireT.NoError(bankKeeper.SendCoins(ctx, holderA, holderB, sdk.NewCoins(sdk.NewInt64Coin(denom, 100))))
			requireT.True(bankKeeper.GetBalance(ctx, moduleAddr, denom).IsZero())
			requireT.Equal(int64(900), bankKeeper.GetBalance(ctx, holderA, denom).Amount.Int64())
			requireT.Equal(int64(100), bankKeeper.GetBalance(ctx, holderB, denom).Amount.Int64())
		})
	}
}

// TestKeeper_BlockedAdmin_NoChainHalt drives real blocks: an unprivileged issuer of a whitelisted, freezable
// token with a send commission tries to make fee_collector (or distribution) collect the commission.
// Distribution's BeginBlock in the next block must still succeed.
func TestKeeper_BlockedAdmin_NoChainHalt(t *testing.T) {
	withModuleAdminGuard(t, 0)
	tests := []struct {
		name string
		// moduleName is the module account the attacker targets.
		moduleName string
		// preexisting sets the module admin directly in state instead of sending MsgTransferAdmin.
		preexisting bool
	}{
		{name: "transfer admin to fee_collector", moduleName: authtypes.FeeCollectorName},
		{name: "transfer admin to distribution", moduleName: "distribution"},
		{name: "fee_collector already admin", moduleName: authtypes.FeeCollectorName, preexisting: true},
		{name: "distribution already admin", moduleName: "distribution", preexisting: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			requireT := require.New(t)
			testApp := simapp.New()
			ctx := testApp.NewContextLegacy(false, tmproto.Header{})
			ftKeeper := testApp.AssetFTKeeper
			bankKeeper := testApp.BankKeeper

			bondDenom, err := testApp.StakingKeeper.BondDenom(ctx)
			requireT.NoError(err)
			feeFunds := sdk.NewCoins(sdk.NewInt64Coin(bondDenom, 1_000_000_000))

			issuer, issuerKey := testApp.GenAccount(ctx)
			holderA, holderAKey := testApp.GenAccount(ctx)
			holderB, _ := testApp.GenAccount(ctx)
			requireT.NoError(testApp.FundAccount(ctx, issuer, feeFunds))
			requireT.NoError(testApp.FundAccount(ctx, holderA, feeFunds))

			denom, err := ftKeeper.Issue(ctx, types.IssueSettings{
				Issuer:             issuer,
				Symbol:             "EVIL",
				Subunit:            "uevil",
				Precision:          6,
				InitialAmount:      sdkmath.NewInt(1_000_000),
				Features:           []types.Feature{types.Feature_whitelisting, types.Feature_freezing},
				SendCommissionRate: sdkmath.LegacyMustNewDecFromStr("0.5"),
			})
			requireT.NoError(err)
			for _, holder := range []sdk.AccAddress{holderA, holderB} {
				requireT.NoError(ftKeeper.SetWhitelistedBalance(ctx, issuer, holder, sdk.NewInt64Coin(denom, 1_000_000)))
			}
			requireT.NoError(bankKeeper.SendCoins(ctx, issuer, holderA, sdk.NewCoins(sdk.NewInt64Coin(denom, 1_000))))

			moduleAddr := authtypes.NewModuleAddress(tc.moduleName)
			if tc.preexisting {
				setAdmin(t, testApp, ctx, denom, moduleAddr)
			}

			fee := sdk.NewInt64Coin(bondDenom, 1_000_000)
			var txs [][]byte
			if !tc.preexisting {
				txs = append(txs, encodeTx(t, testApp, ctx, fee, issuerKey, &types.MsgTransferAdmin{
					Sender: issuer.String(), Account: moduleAddr.String(), Denom: denom,
				}))
			}
			// A -> B pays the send commission to the token admin.
			txs = append(txs, encodeTx(t, testApp, ctx, fee, holderAKey, &banktypes.MsgSend{
				FromAddress: holderA.String(), ToAddress: holderB.String(),
				Amount: sdk.NewCoins(sdk.NewInt64Coin(denom, 100)),
			}))

			// Distribution skips allocation at height 1, so the commission would only be swept in block 2.
			blockTime := time.Now()
			res, err := testApp.App.FinalizeBlock(&abci.RequestFinalizeBlock{Height: 1, Time: blockTime, Txs: txs})
			requireT.NoError(err)
			holderRes := res.TxResults[len(res.TxResults)-1]
			requireT.Zerof(holderRes.Code, "holder transfer failed: %s", holderRes.Log)
			if !tc.preexisting {
				assert.NotZero(t, res.TxResults[0].Code, "MsgTransferAdmin to a module account must be rejected")
			}
			_, err = testApp.Commit()
			requireT.NoError(err)

			checkCtx := testApp.NewContextLegacy(true, tmproto.Header{})
			assert.True(t, bankKeeper.GetBalance(checkCtx, moduleAddr, denom).IsZero(), "commission reached the module account")

			_, err = testApp.App.FinalizeBlock(&abci.RequestFinalizeBlock{Height: 2, Time: blockTime.Add(time.Second)})
			requireT.NoError(err)
		})
	}
}

// TestKeeper_ModuleAdminGuard_InactiveBelowActivationHeight checks that below the activation height
// the binary keeps the v8.0.0 behavior, so nodes can switch binaries before the activation height.
func TestKeeper_ModuleAdminGuard_InactiveBelowActivationHeight(t *testing.T) {
	requireT := require.New(t)
	testApp := simapp.New()
	ctx := testApp.NewContextLegacy(false, tmproto.Header{Height: 10})
	withModuleAdminGuard(t, 11)
	ftKeeper := testApp.AssetFTKeeper
	bankKeeper := testApp.BankKeeper

	issuer := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
	denom, err := ftKeeper.Issue(ctx, types.IssueSettings{
		Issuer:             issuer,
		Symbol:             "DEF",
		Subunit:            "def",
		Precision:          6,
		InitialAmount:      sdkmath.NewInt(1000),
		SendCommissionRate: sdkmath.LegacyMustNewDecFromStr("0.5"),
	})
	requireT.NoError(err)
	holderA := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
	holderB := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
	requireT.NoError(bankKeeper.SendCoins(ctx, issuer, holderA, sdk.NewCoins(sdk.NewInt64Coin(denom, 1000))))

	feeCollector := authtypes.NewModuleAddress(authtypes.FeeCollectorName)
	requireT.NoError(ftKeeper.TransferAdmin(ctx, issuer, feeCollector, denom))
	requireT.NoError(bankKeeper.SendCoins(ctx, holderA, holderB, sdk.NewCoins(sdk.NewInt64Coin(denom, 100))))
	requireT.Equal(int64(50), bankKeeper.GetBalance(ctx, feeCollector, denom).Amount.Int64())

	// From the activation height on, the commission is no longer paid to the module account.
	ctx = ctx.WithBlockHeight(11)
	requireT.NoError(bankKeeper.SendCoins(ctx, holderA, holderB, sdk.NewCoins(sdk.NewInt64Coin(denom, 100))))
	requireT.Equal(int64(50), bankKeeper.GetBalance(ctx, feeCollector, denom).Amount.Int64())
	distribution := authtypes.NewModuleAddress("distribution")
	requireT.ErrorIs(ftKeeper.TransferAdmin(ctx, feeCollector, distribution, denom), cosmoserrors.ErrUnauthorized)
}

// withModuleAdminGuard sets the simapp chain's module admin guard height for a test and restores it afterwards.
func withModuleAdminGuard(t *testing.T, height int64) {
	t.Helper()
	// simapp runs with an empty chain ID.
	chainID := constant.ChainID("")
	restore, existed := constant.ModuleAdminGuardHeights[chainID]
	constant.ModuleAdminGuardHeights[chainID] = height
	t.Cleanup(func() {
		if existed {
			constant.ModuleAdminGuardHeights[chainID] = restore
			return
		}
		delete(constant.ModuleAdminGuardHeights, chainID)
	})
}

// setAdmin overwrites the token admin directly in state, as a pre-existing definition would have it.
func setAdmin(t *testing.T, testApp *simapp.App, ctx sdk.Context, denom string, admin sdk.AccAddress) {
	t.Helper()
	def, err := testApp.AssetFTKeeper.GetDefinition(ctx, denom)
	require.NoError(t, err)
	subunit, issuer, err := types.DeconstructDenom(denom)
	require.NoError(t, err)
	def.Admin = admin.String()
	require.NoError(t, testApp.AssetFTKeeper.SetDefinition(ctx, issuer, subunit, def))
}

// encodeTx signs msgs with key and returns the encoded tx.
func encodeTx(
	t *testing.T, testApp *simapp.App, ctx sdk.Context, fee sdk.Coin, key *secp256k1.PrivKey, msgs ...sdk.Msg,
) []byte {
	t.Helper()
	tx, err := testApp.GenTx(ctx, fee, 2_000_000, key, msgs...)
	require.NoError(t, err)
	bz, err := testApp.TxConfig().TxEncoder()(tx)
	require.NoError(t, err)
	return bz
}
