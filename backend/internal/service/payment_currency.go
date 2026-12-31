package service

import (
	"fmt"
	"log/slog"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/shopspring/decimal"
)

func paymentProviderConfigCurrency(providerKey string, cfg map[string]string) string {
	switch strings.TrimSpace(providerKey) {
	case payment.TypeBinancePay, payment.TypeOKXPay:
		currency, err := payment.NormalizePaymentCurrency(cfg["currency"])
		if err == nil && currency != "USDT" {
			return currency
		}
	case payment.TypeStripe, payment.TypeAirwallex, payment.TypeBEpusdt:
		currency, err := payment.NormalizePaymentCurrency(cfg["currency"])
		if err == nil {
			return currency
		}
	}
	return payment.DefaultPaymentCurrency
}

func PaymentOrderCurrency(order *dbent.PaymentOrder) string {
	if snapshot := psOrderProviderSnapshot(order); snapshot != nil {
		if currency, err := payment.NormalizePaymentCurrency(snapshot.Currency); err == nil {
			return currency
		}
	}
	return payment.DefaultPaymentCurrency
}

func paymentPrincipalBeforeFee(paid, feeRate float64) float64 {
	if paid <= 0 {
		return 0
	}
	amount := decimal.NewFromFloat(paid)
	if feeRate > 0 {
		amount = amount.Div(decimal.NewFromInt(1).Add(decimal.NewFromFloat(feeRate).Shift(-2)))
	}
	return amount.Round(2).InexactFloat64()
}

// PaymentOrderPaidPrincipalCNY 优先使用建单时的券后本金。旧单仅能从人民币网关金额反推。
func PaymentOrderPaidPrincipalCNY(o *dbent.PaymentOrder) float64 {
	if o == nil || o.OrderType != payment.OrderTypeBalance {
		return 0
	}
	if v, ok := o.ProviderSnapshot["paid_principal_cny"]; ok {
		if d, err := decimal.NewFromString(fmt.Sprint(v)); err == nil && d.IsPositive() {
			return d.Round(2).InexactFloat64()
		}
	}
	currency := PaymentOrderCurrency(o)
	raw := psSnapshotStringValue(o.ProviderSnapshot["currency"])
	if currency != "CNY" || (raw != "" && !strings.EqualFold(raw, "CNY")) {
		slog.Warn("订单缺少人民币实付本金，跳过人民币奖池", "order_id", o.ID, "currency", raw)
		return 0
	}
	return paymentPrincipalBeforeFee(o.PayAmount, o.FeeRate)
}
