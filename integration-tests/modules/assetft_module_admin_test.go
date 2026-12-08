//go:build integrationtests

package modules

import (
	"context"
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	cosmoserrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	integrationtests "github.com/tokenize-x/tx-chain/v8/integration-tests"
	"github.com/tokenize-x/tx-chain/v8/pkg/client"
	"github.com/tokenize-x/tx-chain/v8/testutil/integration"
	assetfttypes "github.com/tokenize-x/tx-chain/v8/x/asset/ft/types"
)

// TestAssetFTTransferAdminToModuleAccount checks that an issuer cannot make fee_collector the admin of a
// whitelisted token with a send commission.
// Otherwise the commission lands in fee_collector and distribution's BeginBlock fails on every node.
func TestAssetFTTransferAdminToModuleAccount(t *testing.T) {
	t.Parallel()

	ctx, chain := integrationtests.NewTXChainTestingContext(t)
	requireT := require.New(t)

	issuer := chain.GenAccount()
	holderA := chain.GenAccount()
	holderB := chain.GenAccount()

	chain.FundAccountsWithOptions(ctx, t, []integration.AccWithBalancesOptions{
		{
			Acc: issuer,
			Options: integration.BalancesOptions{
				Messages: []sdk.Msg{
					&assetfttypes.MsgIssue{},
					&assetfttypes.MsgSetWhitelistedLimit{},
					&assetfttypes.MsgSetWhitelistedLimit{},
					&banktypes.MsgSend{},
					&assetfttypes.MsgTransferAdmin{},
				},
				Amount: chain.QueryAssetFTParams(ctx, t).IssueFee.Amount,
			},
		}, {
			Acc: holderA,
			Options: integration.BalancesOptions{
				Messages: []sdk.Msg{&banktypes.MsgSend{}},
			},
		},
	})

	issueMsg := &assetfttypes.MsgIssue{
		Issuer:             issuer.String(),
		Symbol:             "EVIL",
		Subunit:            "uevil",
		Precision:          6,
		InitialAmount:      sdkmath.NewInt(1_000_000),
		Features:           []assetfttypes.Feature{assetfttypes.Feature_whitelisting, assetfttypes.Feature_freezing},
		SendCommissionRate: sdkmath.LegacyMustNewDecFromStr("0.5"),
	}
	denom := assetfttypes.BuildDenom(issueMsg.Subunit, issuer)
	setupMsgs := []sdk.Msg{
		issueMsg,
		&assetfttypes.MsgSetWhitelistedLimit{
			Sender: issuer.String(), Account: holderA.String(), Coin: sdk.NewInt64Coin(denom, 1_000_000),
		},
		&assetfttypes.MsgSetWhitelistedLimit{
			Sender: issuer.String(), Account: holderB.String(), Coin: sdk.NewInt64Coin(denom, 1_000_000),
		},
		&banktypes.MsgSend{
			FromAddress: issuer.String(), ToAddress: holderA.String(),
			Amount: sdk.NewCoins(sdk.NewInt64Coin(denom, 1_000)),
		},
	}
	_, err := client.BroadcastTx(
		ctx,
		chain.ClientContext.WithFromAddress(issuer),
		chain.TxFactory().WithGas(chain.GasLimitByMsgs(setupMsgs...)),
		setupMsgs...,
	)
	requireT.NoError(err)

	feeCollector := authtypes.NewModuleAddress(authtypes.FeeCollectorName)
	transferAdminMsg := &assetfttypes.MsgTransferAdmin{
		Sender: issuer.String(), Account: feeCollector.String(), Denom: denom,
	}
	_, err = client.BroadcastTx(
		ctx,
		chain.ClientContext.WithFromAddress(issuer),
		chain.TxFactory().WithGas(chain.GasLimitByMsgs(transferAdminMsg)),
		transferAdminMsg,
	)
	assert.True(t, cosmoserrors.ErrUnauthorized.Is(err), "MsgTransferAdmin to fee_collector must be rejected: %v", err)

	// A -> B pays the send commission to the token admin.
	sendMsg := &banktypes.MsgSend{
		FromAddress: holderA.String(), ToAddress: holderB.String(),
		Amount: sdk.NewCoins(sdk.NewInt64Coin(denom, 100)),
	}
	res, err := client.BroadcastTx(
		ctx,
		chain.ClientContext.WithFromAddress(holderA),
		chain.TxFactory().WithGas(chain.GasLimitByMsgs(sendMsg)),
		sendMsg,
	)
	requireT.NoError(err)

	// The chain must keep producing blocks after the block that included the commission.
	awaitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	requireT.NoError(client.AwaitNextBlocks(awaitCtx, chain.ClientContext, 3), "chain stopped after height %d", res.Height)

	bankClient := banktypes.NewQueryClient(chain.ClientContext)
	balance, err := bankClient.Balance(ctx, &banktypes.QueryBalanceRequest{Address: feeCollector.String(), Denom: denom})
	requireT.NoError(err)
	requireT.True(balance.Balance.IsZero(), "commission reached fee_collector: %s", balance.Balance)
}
