package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// One configured shop. A changed product, price, or payment rail needs review.
const (
	liandongOrigin      = "https://wzyp.cn"
	liandongToken       = "WMCNSL0W"
	liandongURL         = liandongOrigin + "/shop/" + liandongToken
	SettingLiandongName = "liandong_display_name"
)

var liandongFaces = map[string]int{
	"1gnhd6": 1, "m0ow5x": 5, "iwe4b7": 10, "54jlpj": 30, "ube62u": 50, "1zwblc": 100,
	"c3m0iv": 200, "h99tlh": 500, "bkpse6": 1000,
}

func LiandongPilot() bool { return pcEnvBoolOverride("LIANDONG_ADMIN_TEST", false) }
func (s *CatfkService) liandongService() *CatfkService {
	return &CatfkService{settings: s.settings, redeem: s.redeem, client: s.client, liandong: true}
}

type LiandongCatalog struct {
	Channel string      `json:"channel,omitempty"`
	Name    string      `json:"display_name"`
	Faces   []int       `json:"faces"`
	Prices  map[int]int `json:"prices,omitempty"`
	Fee     int         `json:"fee_rate"`
}

func (s *CatfkService) liandongSettings(ctx context.Context) (string, error) {
	if !LiandongPilot() {
		return "", infraerrors.NotFound("LIANDONG_DISABLED", "Channel unavailable")
	}
	vals, err := s.settings.settingRepo.GetMultiple(ctx, []string{SettingPaymentEnabled, SettingBalancePayDisabled, SettingLiandongName})
	if err != nil || vals[SettingPaymentEnabled] != "true" || vals[SettingBalancePayDisabled] == "true" {
		return "", infraerrors.Forbidden("PAYMENT_DISABLED", "Recharge disabled")
	}
	name := strings.TrimSpace(vals[SettingLiandongName])
	if name == "" {
		name = "链动小铺（微信支付）"
	}
	return name, nil
}

func liandongTotal(face int) json.Number {
	return json.Number(fmt.Sprintf("%d.%02d", face*103/100, face*3%100))
}

func liandongFormatFen(fen int) json.Number {
	return json.Number(fmt.Sprintf("%d.%02d", fen/100, fen%100))
}

func (s *CatfkService) liandongPaymentConfig(ctx context.Context, feeRate float64) *PaymentConfig {
	mult := 1.0
	mode := RechargeBonusModeBonus
	var starts, ends string
	var tiers []RechargeBonusTier
	if s != nil && s.settings != nil && s.settings.settingRepo != nil {
		if vals, err := s.settings.settingRepo.GetMultiple(ctx, []string{
			SettingBalanceRechargeMult,
			SettingRechargeBonusMode,
			SettingRechargeBonusTiers, SettingRechargeBonusStartsAt, SettingRechargeBonusEndsAt,
		}); err == nil {
			if parsed, e := strconv.ParseFloat(strings.TrimSpace(vals[SettingBalanceRechargeMult]), 64); e == nil {
				mult = normalizeBalanceRechargeMultiplier(parsed)
			}
			if m, ok := NormalizeRechargeBonusMode(vals[SettingRechargeBonusMode]); ok {
				mode = m
			}
			starts, ends = vals[SettingRechargeBonusStartsAt], vals[SettingRechargeBonusEndsAt]
			tiers = parseRechargeBonusTiers(vals[SettingRechargeBonusTiers])
		}
	}
	return &PaymentConfig{
		Enabled:                   true,
		BalanceRechargeMultiplier: mult,
		RechargeFeeRate:           feeRate,
		RechargeBonusMode:         mode,
		RechargeBonusTiers:        tiers,
		RechargeBonusStartsAt:     starts,
		RechargeBonusEndsAt:       ends,
	}
}

func (s *CatfkService) AssistantTargets(ctx context.Context) map[string]int {
	out := make(map[string]int, len(liandongFaces))
	cfg := s.liandongPaymentConfig(ctx, 0)
	for goodsKey, face := range liandongFaces {
		basePay := float64(face) / cfg.BalanceRechargeMultiplier
		pay := basePay
		if cfg.RechargeBonusMode == RechargeBonusModeDiscount {
			pay = quoteRechargeBonus(cfg, basePay, "CNY").PayBase
		}
		fen := int(math.Round(pay * 100))
		if ldValidFen(face, fen) {
			out[goodsKey] = fen
		} else {
			out[goodsKey] = face * 100
		}
	}
	return out
}
