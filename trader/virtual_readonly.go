package trader

import (
	"errors"
	"fmt"
	"time"

	"bunnytrade/market"
	"bunnytrade/trader/types"
)

const DefaultAdvisoryVirtualBalance = 1000.0

var errAdvisoryReadOnly = errors.New("advisory read-only mode: order execution is disabled")

// VirtualReadOnlyTrader provides a zero-position, fixed-balance account view
// for advisory ("盯盘 AI") traders that do not bind a real exchange account.
type VirtualReadOnlyTrader struct {
	balance float64
}

var _ Trader = (*VirtualReadOnlyTrader)(nil)

// NewVirtualReadOnlyTrader creates a virtual read-only trader with default 1000 USDT when <= 0.
func NewVirtualReadOnlyTrader(initialBalance float64) *VirtualReadOnlyTrader {
	if initialBalance <= 0 {
		initialBalance = DefaultAdvisoryVirtualBalance
	}
	return &VirtualReadOnlyTrader{balance: initialBalance}
}

func (v *VirtualReadOnlyTrader) GetBalance() (map[string]interface{}, error) {
	return map[string]interface{}{
		"totalWalletBalance":    v.balance,
		"availableBalance":      v.balance,
		"totalUnrealizedProfit": 0.0,
		"totalEquity":           v.balance,
		"total_equity":          v.balance,
	}, nil
}

func (v *VirtualReadOnlyTrader) GetPositions() ([]map[string]interface{}, error) {
	return []map[string]interface{}{}, nil
}

func (v *VirtualReadOnlyTrader) GetMarketPrice(symbol string) (float64, error) {
	data, err := market.Get(symbol)
	if err != nil {
		return 0, err
	}
	if data == nil || data.CurrentPrice <= 0 {
		return 0, fmt.Errorf("market price unavailable for %s", symbol)
	}
	return data.CurrentPrice, nil
}

func (v *VirtualReadOnlyTrader) FormatQuantity(_ string, quantity float64) (string, error) {
	return fmt.Sprintf("%.6f", quantity), nil
}

func (v *VirtualReadOnlyTrader) GetOpenOrders(_ string) ([]OpenOrder, error) {
	return []OpenOrder{}, nil
}

func (v *VirtualReadOnlyTrader) GetClosedPnL(_ time.Time, _ int) ([]ClosedPnLRecord, error) {
	return []ClosedPnLRecord{}, nil
}

func (v *VirtualReadOnlyTrader) SupportsTrailingStop() bool {
	return false
}

func (v *VirtualReadOnlyTrader) GetTrailingStop(_, _ string) (*types.TrailingStopOrder, error) {
	return nil, nil
}

func (v *VirtualReadOnlyTrader) OpenLong(_ string, _ float64, _ int) (map[string]interface{}, error) {
	return nil, errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) OpenShort(_ string, _ float64, _ int) (map[string]interface{}, error) {
	return nil, errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) CloseLong(_ string, _ float64) (map[string]interface{}, error) {
	return nil, errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) CloseShort(_ string, _ float64) (map[string]interface{}, error) {
	return nil, errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) SetLeverage(_ string, _ int) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) SetMarginMode(_ string, _ bool) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) SetStopLoss(_, _ string, _, _ float64) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) SetTakeProfit(_, _ string, _, _ float64) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) CancelStopLossOrders(_ string) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) CancelTakeProfitOrders(_ string) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) CancelAllOrders(_ string) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) CancelStopOrders(_ string) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) GetOrderStatus(_, _ string) (map[string]interface{}, error) {
	return nil, errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) SetStopLossClosePosition(_, _ string, _ float64) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) SetTrailingStop(_, _ string, _, _, _ float64) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) UpdateTrailingStop(_, _ string, _, _ float64) error {
	return errAdvisoryReadOnly
}

func (v *VirtualReadOnlyTrader) CancelTrailingStop(_, _ string) error {
	return errAdvisoryReadOnly
}
