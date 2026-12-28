// Package ordersettlements marks a PENDING_PAYMENT draft order as paid and cuts
// its stock in the same transaction.
package ordersettlements

import (
	"errors"
	"net/http"
	"uuid"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/authn"
	"app/models"
	"app/support/api"
)

// Store settles the order and answers with its paid state.
func Store(r *web.Request) *web.Response {
	order, err := settle(r)
	if err != nil {
		return refusal(err)
	}

	return api.OK(map[string]any{"order": order})
}

// StorePage settles the draft from the history page, flashing the result or
// answering the order field when the order is no longer waiting for payment.
func StorePage(r *web.Request) *web.Response {
	order, err := settle(r)
	if err != nil {
		var missing actions.OrderNotFoundError
		if errors.As(err, &missing) {
			return web.Abort(http.StatusNotFound)
		}
		if isRefusal(err) {
			return web.Invalid("order", err.Error())
		}

		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Pesanan "+order.OrderNumber+" dilunasi.")

	return web.Back()
}

func settle(r *web.Request) (models.Order, error) {
	tenant := authn.CurrentTenant(r)

	orderID, err := uuid.Parse(r.PathValue("order"))
	if err != nil {
		return models.Order{}, actions.OrderNotFoundError{}
	}

	return actions.SettlePendingOrder(r, tenant.ID, orderID)
}

// refusal maps a domain refusal to its status, keeping internal failures on
// web.Fail so no SQL or stack detail reaches the client.
func refusal(err error) *web.Response {
	var missing actions.OrderNotFoundError
	if errors.As(err, &missing) {
		return api.NotFound(missing.Error())
	}

	var notSettleable actions.OrderNotSettleableError
	if errors.As(err, &notSettleable) {
		return api.Conflict(notSettleable.Error())
	}

	if errors.Is(err, actions.ErrIntentNotPending) {
		return api.Conflict(err.Error())
	}

	if isStockRefusal(err) {
		return api.Conflict(err.Error())
	}

	return web.Fail(err)
}

// isRefusal reports the domain refusals the history page shows on the order
// field instead of as a server error.
func isRefusal(err error) bool {
	var notSettleable actions.OrderNotSettleableError
	if errors.As(err, &notSettleable) {
		return true
	}
	if errors.Is(err, actions.ErrIntentNotPending) {
		return true
	}

	return isStockRefusal(err)
}

// isStockRefusal reports a settlement refused because the shelf cannot cover it.
func isStockRefusal(err error) bool {
	var stock actions.SettlementStockError
	var check actions.StockConflictError

	return errors.As(err, &stock) || errors.As(err, &check)
}
