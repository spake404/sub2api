//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"sort"
	"strings"
	"time"
)

// An administrator may verify connectivity before enabling the pilot. No order is created.
func (s *CatfkService) LiandongProbe(ctx context.Context) (*LiandongCatalog, error) {
	shop, err := s.liandongService().shop(ctx)
	if err != nil {
		return nil, err
	}
	catalog, err := shop.liandongCatalog(ctx, "")
	if err != nil || len(catalog.Faces) == 0 {
		return catalog, err
	}
	face := catalog.Faces[0]
	_, _, err = shop.liandongQuote(ctx, face, liandongTotal(face))
	return catalog, err
}

func (s *CatfkService) LiandongProducts(ctx context.Context) (*LiandongCatalog, error) {
	name, err := s.liandongSettings(ctx)
	if err != nil {
		return nil, err
	}
	shop, err := s.liandongService().shop(ctx)
	if err != nil {
		return nil, err
	}
	return shop.liandongCatalog(ctx, name)
}
func (shop *catfkShop) liandongCatalog(ctx context.Context, name string) (*LiandongCatalog, error) {
	items, err := shop.products(ctx)
	if err != nil {
		return nil, err
	}
	var channels []struct {
		ID     int         `json:"id"`
		Status int         `json:"status"`
		Code   string      `json:"code"`
		Rate   json.Number `json:"rate"`
	}
	if err = shop.post(ctx, "Shop/getUserChannel", map[string]string{"token": shop.token}, &channels); err != nil {
		return nil, err
	}
	ok := false
	for _, v := range channels {
		if v.ID == 1 && v.Status == 1 && v.Code == "AlipayPc" && v.Rate == "3" {
			ok = true
		}
	}
	if !ok {
		return nil, errCatfkUpstream
	}
	out := &LiandongCatalog{Name: name, Fee: 3, Faces: []int{}}
	for _, v := range items {
		face := liandongFaces[v.Key]
		price, err := v.Price.Float64()
		if err == nil && face > 0 && price == float64(face) && strings.HasPrefix(v.Name, fmt.Sprintf("API额度%d$", face)) && v.Stock >= 1 && v.Minimum == 1 {
			out.Faces = append(out.Faces, face)
		}
	}
	sort.Ints(out.Faces)
	return out, nil
}
func (shop *catfkShop) liandongQuote(ctx context.Context, face int, expected json.Number) (CatfkPurchase, map[string]any, error) {
	var input CatfkPurchase
	invalid := infraerrors.BadRequest("LIANDONG_INVALID_AMOUNT", "Unavailable denomination")
	for key, n := range liandongFaces {
		if n == face {
			input.Key = key
		}
	}
	if input.Key == "" {
		return input, nil, invalid
	}
	input.Quantity = 1
	input.ExpectedTotal = liandongTotal(face)
	if !catfkCheckoutAmount.MatchString(expected.String()) || normalizeCatfkAmount(expected.String()) != normalizeCatfkAmount(input.ExpectedTotal.String()) {
		return input, nil, errCatfkPriceChanged
	}
	catalog, err := shop.liandongCatalog(ctx, "")
	if err != nil {
		return input, nil, err
	}
	i := sort.SearchInts(catalog.Faces, face)
	if i == len(catalog.Faces) || catalog.Faces[i] != face {
		return input, nil, invalid
	}
	params := map[string]any{"goods_key": input.Key, "quantity": 1, "coupon_code": "", "channel_id": 1}
	var q CatfkQuote
	if err = shop.post(ctx, "Shop/getGoodsPrice", params, &q); err != nil {
		return input, nil, err
	}
	if !catfkCheckoutAmount.MatchString(q.Total.String()) || normalizeCatfkAmount(q.Total.String()) != normalizeCatfkAmount(input.ExpectedTotal.String()) || normalizeCatfkAmount(q.Original.String()) != normalizeCatfkAmount(fmt.Sprint(face)) {
		return input, nil, errCatfkPriceChanged
	}
	return input, params, nil
}
func (s *CatfkService) LiandongCreate(ctx context.Context, userID int64, face int, expected json.Number) (*CatfkPayment, error) {
	if _, err := s.liandongSettings(ctx); err != nil {
		return nil, err
	}
	ld := s.liandongService()
	shop, err := ld.shop(ctx)
	if err != nil {
		return nil, err
	}
	input, params, err := shop.liandongQuote(ctx, face, expected)
	if err != nil {
		return nil, err
	}
	if _, err = s.liandongSettings(ctx); err != nil {
		return nil, err
	}
	// Shop allows arbitrary contact. Do not disclose the local account email.
	params["contact"] = "LD" + shop.visitor[:16]
	params["query_password"] = ""
	params["select_cards_ids"] = []int{}
	params["extend"] = map[string]any{}
	var payment CatfkPayment
	orderCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	if err = shop.post(orderCtx, "Pay/order", params, &payment); err != nil {
		return nil, err
	}
	return ld.acceptLiandongPayment(ctx, userID, shop, input, payment)
}

// Only admit a verified single-card quote to the reconciliation queue. Never
// allow a rejected cashier response to become eligible for automatic redemption.
func (ld *CatfkService) acceptLiandongPayment(ctx context.Context, userID int64, shop *catfkShop, input CatfkPurchase, payment CatfkPayment) (*CatfkPayment, error) {
	face := liandongFaces[input.Key]
	if !ld.liandong || shop.url != liandongURL || face == 0 || input.Quantity != 1 || input.Coupon != "" || !catfkTradePattern.MatchString(payment.TradeNo) ||
		payment.PayURL != liandongOrigin+"/shopApi/Pay/payment?trade_no="+payment.TradeNo {
		return nil, errCatfkUpstream
	}
	for _, v := range []json.Number{input.ExpectedTotal, payment.Total} {
		if !catfkCheckoutAmount.MatchString(v.String()) || normalizeCatfkAmount(v.String()) != normalizeCatfkAmount(liandongTotal(face).String()) {
			return nil, errCatfkPriceChanged
		}
	}
	payment.QRCode = ""
	return ld.savePayment(ctx, userID, shop, input, payment)
}

func (s *CatfkService) LiandongCheck(ctx context.Context, userID int64, trade string) (*CatfkOrder, error) {
	return s.liandongService().Check(ctx, userID, trade, true)
}
