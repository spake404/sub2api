//go:build unit

package service

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMCWalletPrincipalCap(t *testing.T) {
	for _, tc := range []struct {
		name            string
		wallet          MCWallet
		remaining, want int64
	}{
		{"无证明的余额", MCWallet{Balance: 100, Recharge: 100}, 0, 0},
		{"已证本金外还有历史差额", MCWallet{Balance: 200, Principal: 70}, 0, 70},
		{"纯赠金", MCWallet{Balance: 100, Gifts: 100}, 100, 0},
		{"加赠先抵扣", MCWallet{Balance: 105, Principal: 100, Gifts: 20, API: 15}, 5, 100},
		{"超出赠金部分只扣一次", MCWallet{Balance: 90, Principal: 100, Gifts: 20, API: 30, PrincipalAPI: 10}, 0, 90},
		{"后发赠金不能恢复本金", MCWallet{Balance: 110, Principal: 100, Gifts: 40, API: 30, PrincipalAPI: 10}, 20, 90},
		{"不能用未核实余额替换已花本金", MCWallet{Balance: 300, Principal: 100, MarketSpend: 30, PrincipalAPI: 20}, 0, 50},
		{"在途消费已计入归属", MCWallet{Balance: 100, Principal: 100, Pending: 15, PrincipalAPI: 15, API: 15}, 0, 85},
		{"负余额", MCWallet{Balance: -1, Principal: 100}, 0, 0},
		{"大额扣减不溢出", MCWallet{Balance: math.MaxInt64, Principal: 1, PrincipalAPI: math.MaxInt64, MarketSpend: math.MaxInt64}, 0, 0},
		{"负数下溢", MCWallet{Balance: math.MinInt64, Principal: 100, Pending: 2}, 0, 0},
		{"冻结与扣款", MCWallet{Balance: 100, Principal: 90, Reserved: 10, OtherDebits: 30}, 0, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := tc.wallet
			w.applyPrincipal(tc.remaining)
			require.Equal(t, tc.want, w.Eligible)
			require.Equal(t, mcUSD(tc.want), w.PurchasableBalance)
			require.Equal(t, mcUSD(w.Balance), w.TotalBalance)
			require.Equal(t, mcUSD(mcPositive(w.Balance)-tc.want), w.RestrictedBalance)
			require.Error(t, w.canBuy(tc.want+1))
			if tc.want > 0 {
				require.NoError(t, w.canBuy(tc.want))
			}
		})
	}
}
