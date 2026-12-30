package actions

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/models"
)

// Line is one product and how many portions the cart holds.
type Line struct {
	ProductID uuid.UUID
	Quantity  int
}

// CheckoutInput is the validated cart handed to Checkout.
type CheckoutInput struct {
	CashierID         *uuid.UUID
	Channel           models.Channel
	ServiceIdentifier *string
	ExternalOrderID   *string
	PromoSubsidy      numeric.Decimal
	PaymentMethod     models.PaymentMethod
	CashReceived      *numeric.Decimal
	Lines             []Line
	AutoQueue         bool
	// AwaitPayment writes the order as a PENDING_PAYMENT draft instead of a
	// completed sale: no stock moves and no revenue is booked until its charge
	// settles, so the counter only prints after the money arrives.
	AwaitPayment bool
}

// CheckoutResult carries the committed order and its item snapshots.
type CheckoutResult struct {
	Order models.Order
	Items []models.OrderItem
}

// DraftOrder is the order a QRIS counter charge is raised against: the cart is
// priced from the database, written as PENDING_PAYMENT, and left for the charge
// to settle. No stock moves until the money arrives.
type DraftOrder struct {
	Order     models.Order
	Items     []models.OrderItem
	BaseTotal numeric.Decimal
}

// OpenDraftOrder prices a cart from the database and writes it as a draft order.
// The caller's own amount is never trusted: every line is looked up in the
// tenant's catalogue, so a tampered total cannot open a cheaper QR.
func OpenDraftOrder(ctx context.Context, tenant *models.Tenant, input CheckoutInput) (DraftOrder, error) {
	if len(input.Lines) == 0 {
		return DraftOrder{}, EmptyCartError{}
	}

	byProduct, err := loadProducts(ctx, tenant.ID, input.Lines)
	if err != nil {
		return DraftOrder{}, err
	}

	gross := grossAmount(byProduct, input.Lines)
	tax := percentOf(gross, tenant.PB1TaxPct)
	commission := percentOf(gross, tenant.CommissionFor(input.Channel))
	subsidy := clampSubsidy(input.PromoSubsidy, gross)

	var draft DraftOrder

	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		reference, err := serviceReference(ctx, tenant.ID, input, now)
		if err != nil {
			return err
		}
		order := models.Order{
			TenantID:           tenant.ID,
			CashierID:          input.CashierID,
			OrderNumber:        orderNumber(input.Channel, now),
			Channel:            input.Channel,
			ExternalOrderID:    input.ExternalOrderID,
			ServiceIdentifier:  reference,
			Status:             models.StatusPendingPayment,
			GrossAmount:        gross,
			TaxAmount:          tax,
			PlatformCommission: commission,
			PromoSubsidy:       subsidy,
			NetPayout:          gross.Sub(commission).Sub(subsidy),
			PaymentMethod:      models.PaymentQRIS,
		}
		if err := model.Create(ctx, &order); err != nil {
			return err
		}

		items, err := createItems(ctx, order.ID, byProduct, input.Lines)
		if err != nil {
			return err
		}

		draft = DraftOrder{Order: order, Items: items, BaseTotal: gross.Add(tax)}

		return nil
	})
	if err != nil {
		return DraftOrder{}, err
	}

	return draft, nil
}

func serviceReference(ctx context.Context, tenantID uuid.UUID, input CheckoutInput, now time.Time) (*string, error) {
	if !input.AutoQueue || input.Channel != models.ChannelTakeaway {
		return input.ServiceIdentifier, nil
	}

	sequence, err := db.SelectOne[int64](ctx, `
		insert into takeaway_queues (tenant_id, queue_date, last_number)
		values (?, cast(? as date), 1)
		on conflict (tenant_id, queue_date) do update
		set last_number = takeaway_queues.last_number + 1
		returning last_number`, tenantID, now.In(wib).Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("allocate takeaway number: %w", err)
	}

	const numbersPerPrefix = 99
	prefix := ""
	for block := (sequence-1)/numbersPerPrefix + 1; block > 0; block = (block - 1) / 26 {
		prefix = string(rune('A'+(block-1)%26)) + prefix
	}
	reference := fmt.Sprintf("%s-%02d", prefix, (sequence-1)%numbersPerPrefix+1)
	return &reference, nil
}

// EmptyCartError reports a charge opened without a single line.
type EmptyCartError struct{}

func (EmptyCartError) Error() string {
	return "Keranjang tidak boleh kosong."
}

func (EmptyCartError) StatusCode() int {
	return http.StatusUnprocessableEntity
}

// SettleOrder flips a draft order to COMPLETED and cuts its stock. It runs inside
// the caller's transaction, after the charge's PENDING guard already passed, so a
// webhook racing a manual confirm can only ever settle once. Materials are locked
// in ascending id order and scoped to the tenant.
//
// A webhook settlement never fails on a dry shelf: the money already arrived, so
// the order still completes and the shortage is reported to the caller instead.
func SettleOrder(ctx context.Context, tenantID, orderID uuid.UUID, allowShort bool) (bool, error) {
	now := date.Now(ctx).UTC()

	result, err := db.Exec(ctx,
		"update orders set status = ?, paid_at = ? where id = ? and tenant_id = ? and status = ?",
		models.StatusCompleted, now, orderID, tenantID, models.StatusPendingPayment,
	)
	if err != nil {
		return false, fmt.Errorf("settle order: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("settle order rows: %w", err)
	}
	if affected == 0 {
		return false, ErrDraftOrderMissing{}
	}

	required, err := orderMaterials(ctx, tenantID, orderID)
	if err != nil {
		return false, err
	}

	short, err := deductStock(ctx, tenantID, orderID, required, allowShort)
	if err != nil {
		return false, err
	}

	return short, nil
}

// SettlePendingOrder marks a PENDING_PAYMENT order as paid and cuts its stock in
// one transaction. The row is locked inside the tenant and the status guard sits
// in the update itself, so a double click or a racing settle can only ever move
// the order once: the loser sees a conflict and leaves stock and ledger alone.
//
// A draft that carries an open counter charge settles through that charge, so
// the intent and the order move together: the cashier can never complete an
// unpaid QR sale, and the listener can never settle the same draft twice.
func SettlePendingOrder(ctx context.Context, tenantID, orderID uuid.UUID) (models.Order, error) {
	var settled models.Order

	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx).UTC()

		// The intent is locked before the order because every other settlement
		// path locks the intent first, so the two can never deadlock.
		intent, hasIntent, err := orderIntent(ctx, tenantID, orderID)
		if err != nil {
			return err
		}

		locked, err := lockPendingOrder(ctx, tenantID, orderID)
		if err != nil {
			return err
		}

		if hasIntent && intent.Pending(now) {
			return settleOrderIntent(ctx, tenantID, orderID, &intent, now, &settled)
		}
		if hasIntent && intent.Status == models.IntentPaid {
			return ErrIntentNotPending
		}
		if hasIntent && intent.Status == models.IntentPending {
			if err := retireIntent(ctx, tenantID, intent.ID); err != nil {
				return err
			}
		}

		settled, err = settleOrderDirectly(ctx, tenantID, locked, now)

		return err
	})

	return settled, err
}

// orderIntent locks the draft's counter charge, if one exists.
func orderIntent(ctx context.Context, tenantID, orderID uuid.UUID) (models.PaymentIntent, bool, error) {
	intent, err := db.SelectOne[models.PaymentIntent](ctx,
		`select * from payment_intents
		 where tenant_id = ? and order_id = ? and type = ?
		 order by created_at desc limit 1 for update`,
		tenantID, orderID, models.IntentPOS,
	)
	if db.IsNotFound(err) {
		return models.PaymentIntent{}, false, nil
	}
	if err != nil {
		return models.PaymentIntent{}, false, fmt.Errorf("settle order: lock intent: %w", err)
	}

	return intent, true, nil
}

// lockPendingOrder loads the tenant's draft under a row lock and refuses an
// order that already left the PENDING_PAYMENT state.
func lockPendingOrder(ctx context.Context, tenantID, orderID uuid.UUID) (models.Order, error) {
	locked, err := db.SelectOne[models.Order](ctx,
		"select * from orders where id = ? and tenant_id = ? for update",
		orderID, tenantID,
	)
	if db.IsNotFound(err) {
		return models.Order{}, OrderNotFoundError{}
	}
	if err != nil {
		return models.Order{}, fmt.Errorf("settle order: lock: %w", err)
	}
	if locked.Status != models.StatusPendingPayment {
		return models.Order{}, OrderNotSettleableError{Status: locked.Status}
	}

	return locked, nil
}

// settleOrderIntent settles the linked charge, which completes the order and
// cuts its stock in this transaction, then retires the shop's other charges.
func settleOrderIntent(ctx context.Context, tenantID, orderID uuid.UUID, intent *models.PaymentIntent, now time.Time, settled *models.Order) error {
	if err := settle(ctx, intent, models.VerifiedManual, now); err != nil {
		return stockConflict(err)
	}
	if err := expireSiblings(ctx, tenantID, intent); err != nil {
		return err
	}

	reloaded, err := db.SelectOne[models.Order](ctx,
		"select * from orders where id = ? and tenant_id = ?", orderID, tenantID)
	if err != nil {
		return fmt.Errorf("settle order: reload: %w", err)
	}
	*settled = reloaded

	return nil
}

// retireIntent closes a charge that expired while its draft stayed open, so a
// late listener notification cannot pay it after the counter took the sale.
func retireIntent(ctx context.Context, tenantID, intentID uuid.UUID) error {
	if _, err := db.Exec(ctx,
		"update payment_intents set status = ? where id = ? and tenant_id = ? and status = ?",
		models.IntentExpired, intentID, tenantID, models.IntentPending,
	); err != nil {
		return fmt.Errorf("settle order: retire intent: %w", err)
	}

	return nil
}

// settleOrderDirectly completes a draft that has no payable charge left.
func settleOrderDirectly(ctx context.Context, tenantID uuid.UUID, locked models.Order, now time.Time) (models.Order, error) {
	result, err := db.Exec(ctx,
		"update orders set status = ?, paid_at = ? where id = ? and tenant_id = ? and status = ?",
		models.StatusCompleted, now, locked.ID, tenantID, models.StatusPendingPayment,
	)
	if err != nil {
		return models.Order{}, stockConflict(err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return models.Order{}, fmt.Errorf("settle order: rows: %w", err)
	}
	if affected == 0 {
		return models.Order{}, OrderNotSettleableError{Status: locked.Status}
	}

	required, err := orderMaterials(ctx, tenantID, locked.ID)
	if err != nil {
		return models.Order{}, err
	}
	if _, err := deductStock(ctx, tenantID, locked.ID, required, false); err != nil {
		return models.Order{}, stockConflict(err)
	}

	locked.Status = models.StatusCompleted
	locked.PaidAt = &now

	return locked, nil
}

// OrderNotFoundError reports an order id missing inside the calling tenant, so
// another shop's order is indistinguishable from one that never existed.
type OrderNotFoundError struct{}

func (OrderNotFoundError) Error() string {
	return "Pesanan tidak ditemukan."
}

func (OrderNotFoundError) StatusCode() int {
	return http.StatusNotFound
}

// OrderNotSettleableError reports a settle of an order that already left the
// PENDING_PAYMENT draft state.
type OrderNotSettleableError struct {
	Status models.OrderStatus
}

func (OrderNotSettleableError) Error() string {
	return "Pesanan tidak menunggu pembayaran."
}

func (OrderNotSettleableError) StatusCode() int {
	return http.StatusConflict
}

// ProductNotFoundError reports a cart line naming a product outside the
// tenant's catalogue, so a foreign id answers 422 instead of a 500.
type ProductNotFoundError struct{}

func (ProductNotFoundError) Error() string {
	return "Produk tidak ditemukan."
}

func (ProductNotFoundError) StatusCode() int {
	return http.StatusUnprocessableEntity
}

// MaterialNotFoundError reports a recipe naming a material outside the tenant.
type MaterialNotFoundError struct{}

func (MaterialNotFoundError) Error() string {
	return "Bahan baku tidak ditemukan."
}

func (MaterialNotFoundError) StatusCode() int {
	return http.StatusUnprocessableEntity
}

// SettlementStockError refuses a settlement whose shelf cannot cover the sale.
// It answers 409 rather than the checkout's 422: the order is valid, only stock
// stands in the way.
type SettlementStockError struct {
	Shortages []Shortage
}

func (e SettlementStockError) Error() string {
	return InsufficientStockError{Shortages: e.Shortages}.Error()
}

func (SettlementStockError) StatusCode() int {
	return http.StatusConflict
}

// StockConflictError is the 409 answer when the database itself rejects the
// stock write through a check constraint.
type StockConflictError struct{}

func (StockConflictError) Error() string {
	return "Stok bahan baku tidak cukup untuk melunasi pesanan."
}

func (StockConflictError) StatusCode() int {
	return http.StatusConflict
}

// pgCheckViolation is PostgreSQL's SQLSTATE for a violated check constraint.
const pgCheckViolation = "23514"

// stockConflict turns a dry shelf or a check-constraint rejection into the 409
// the counter understands, without borrowing checkout's 422 or a 500.
func stockConflict(err error) error {
	var insufficient InsufficientStockError
	if errors.As(err, &insufficient) {
		return SettlementStockError{Shortages: insufficient.Shortages}
	}

	var queryErr *db.QueryError
	if errors.As(err, &queryErr) && queryErr.Code == pgCheckViolation {
		return StockConflictError{}
	}

	return err
}

// ErrDraftOrderMissing reports a charge whose draft order was already settled or
// is no longer waiting for payment.
type ErrDraftOrderMissing struct{}

func (ErrDraftOrderMissing) Error() string {
	return "Pesanan untuk tagihan ini sudah tidak menunggu pembayaran."
}

func (ErrDraftOrderMissing) StatusCode() int {
	return http.StatusConflict
}

// orderMaterials sums the recipe requirement of every line on the order, so the
// deduction is recomputed from what was actually sold.
func orderMaterials(ctx context.Context, tenantID, orderID uuid.UUID) (map[uuid.UUID]numeric.Decimal, error) {
	items, err := db.Select[models.OrderItem](ctx,
		`select oi.* from order_items oi
join orders o on o.id = oi.order_id
where oi.order_id = ? and o.tenant_id = ?`, orderID, tenantID,
	)
	if err != nil {
		return nil, fmt.Errorf("settle order: read items: %w", err)
	}

	lines := make([]Line, 0, len(items))
	for _, item := range items {
		lines = append(lines, Line{ProductID: item.ProductID, Quantity: item.Quantity})
	}

	return requiredMaterials(ctx, tenantID, lines)
}

// Checkout writes one order atomically: it locks every affected raw material in
// ascending id order, rejects the cart when any combined requirement exceeds
// stock, then deducts stock and records the sale in the ledger. With
// AwaitPayment the sale is written as a PENDING_PAYMENT draft instead and its
// stock is left for the settling charge to cut.
func Checkout(ctx context.Context, tenant *models.Tenant, input CheckoutInput) (CheckoutResult, error) {
	if existing, found, err := findExternalOrder(ctx, tenant.ID, input); err != nil {
		return CheckoutResult{}, err
	} else if found {
		return existing, nil
	}

	byProduct, err := loadProducts(ctx, tenant.ID, input.Lines)
	if err != nil {
		return CheckoutResult{}, err
	}

	var required map[uuid.UUID]numeric.Decimal
	if !input.AwaitPayment {
		required, err = requiredMaterials(ctx, tenant.ID, input.Lines)
		if err != nil {
			return CheckoutResult{}, err
		}
	}

	gross := grossAmount(byProduct, input.Lines)
	tax := percentOf(gross, tenant.PB1TaxPct)
	commission := percentOf(gross, tenant.CommissionFor(input.Channel))
	subsidy := clampSubsidy(input.PromoSubsidy, gross)

	status := models.StatusCompleted
	if input.AwaitPayment {
		status = models.StatusPendingPayment
	}

	var result CheckoutResult

	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		reference, err := serviceReference(ctx, tenant.ID, input, now)
		if err != nil {
			return err
		}
		order := models.Order{
			TenantID:           tenant.ID,
			CashierID:          input.CashierID,
			OrderNumber:        orderNumber(input.Channel, now),
			Channel:            input.Channel,
			ExternalOrderID:    input.ExternalOrderID,
			ServiceIdentifier:  reference,
			Status:             status,
			GrossAmount:        gross,
			TaxAmount:          tax,
			PlatformCommission: commission,
			PromoSubsidy:       subsidy,
			NetPayout:          gross.Sub(commission).Sub(subsidy),
			PaymentMethod:      paymentMethodFor(input),
			CashReceived:       input.CashReceived,
		}
		if err := model.Create(ctx, &order); err != nil {
			return err
		}

		if !input.AwaitPayment {
			if _, err := deductStock(ctx, tenant.ID, order.ID, required, false); err != nil {
				return err
			}
		}

		items, err := createItems(ctx, order.ID, byProduct, input.Lines)
		if err != nil {
			return err
		}

		result = CheckoutResult{Order: order, Items: items}

		return nil
	})
	if db.IsUniqueViolation(err) {
		existing, found, lookupErr := findExternalOrder(ctx, tenant.ID, input)
		if lookupErr != nil {
			return CheckoutResult{}, lookupErr
		}
		if found {
			return existing, nil
		}
	}
	if err != nil {
		return CheckoutResult{}, err
	}

	return result, nil
}

// Void cancels an unpaid draft order. A paid sale is immutable: only a
// PENDING_PAYMENT draft may be cancelled, and cancelling it retires its open
// charge so the unique code slot is free for the next order. Anything else is
// refused before a single row changes.
func Void(ctx context.Context, tenantID, orderID uuid.UUID) (models.Order, error) {
	var order models.Order

	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := db.SelectOne[models.Order](ctx,
			"select * from orders where id = ? and tenant_id = ? for update",
			orderID, tenantID,
		)
		if err != nil {
			return err
		}
		if locked.Status == models.StatusCancelled {
			return AlreadyVoidedError{}
		}
		if locked.Status != models.StatusPendingPayment {
			return OrderNotCancellableError{Status: locked.Status}
		}

		result, err := db.Exec(ctx,
			"update orders set status = ? where id = ? and tenant_id = ? and status = ?",
			models.StatusCancelled, locked.ID, tenantID, models.StatusPendingPayment,
		)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return OrderNotCancellableError{Status: locked.Status}
		}

		// The draft's charge retires with it without rewriting its expiry: the
		// audit trail keeps the window the QR was issued for, and the amount
		// stays in cooldown until that window lapses.
		if _, err := db.Exec(ctx,
			"update payment_intents set status = ? where order_id = ? and tenant_id = ? and type = ? and status = ?",
			models.IntentExpired, locked.ID, tenantID, models.IntentPOS, models.IntentPending,
		); err != nil {
			return fmt.Errorf("void order: retire charge: %w", err)
		}

		locked.Status = models.StatusCancelled
		order = locked

		return nil
	})

	return order, err
}

// OrderNotCancellableError reports a void of an order that already left the
// draft state: a paid sale is immutable and never returns its stock.
type OrderNotCancellableError struct {
	Status models.OrderStatus
}

func (OrderNotCancellableError) Error() string {
	return "Pesanan hanya dapat dibatalkan saat menunggu pembayaran."
}

func (OrderNotCancellableError) StatusCode() int {
	return http.StatusConflict
}

// InsufficientStockError reports every material a cart overreaches.
type InsufficientStockError struct {
	Shortages []Shortage
}

type Shortage struct {
	Material  string
	Required  numeric.Decimal
	Available numeric.Decimal
}

func (e InsufficientStockError) Error() string {
	parts := make([]string, len(e.Shortages))
	for i, s := range e.Shortages {
		parts[i] = fmt.Sprintf("%s (butuh %s, tersedia %s)", s.Material, s.Required, s.Available)
	}

	return "Stok bahan baku tidak cukup: " + strings.Join(parts, "; ") + "."
}

func (InsufficientStockError) StatusCode() int {
	return http.StatusUnprocessableEntity
}

// AlreadyVoidedError reports a void of an order that is already cancelled.
type AlreadyVoidedError struct{}

func (AlreadyVoidedError) Error() string {
	return "Pesanan sudah dibatalkan sebelumnya."
}

func (AlreadyVoidedError) StatusCode() int {
	return http.StatusConflict
}

func loadProducts(ctx context.Context, tenantID uuid.UUID, lines []Line) (map[uuid.UUID]models.Product, error) {
	ids := lineProductIDs(lines)

	products, err := db.Select[models.Product](ctx,
		"select * from products where tenant_id = ? and id in (?)",
		tenantID, db.In(ids),
	)
	if err != nil {
		return nil, err
	}

	byID := make(map[uuid.UUID]models.Product, len(products))
	for _, product := range products {
		byID[product.ID] = product
	}

	for _, line := range lines {
		if _, ok := byID[line.ProductID]; !ok {
			return nil, ProductNotFoundError{}
		}
	}

	return byID, nil
}

func requiredMaterials(ctx context.Context, tenantID uuid.UUID, lines []Line) (map[uuid.UUID]numeric.Decimal, error) {
	ids := lineProductIDs(lines)

	recipes, err := db.Select[models.ProductRecipe](ctx,
		`select pr.product_id, pr.raw_material_id, pr.quantity_required
from product_recipes pr
join products p on p.id = pr.product_id
where p.tenant_id = ? and pr.product_id in (?)`,
		tenantID, db.In(ids),
	)
	if err != nil {
		return nil, err
	}

	perProduct := map[uuid.UUID][]models.ProductRecipe{}
	for _, recipe := range recipes {
		perProduct[recipe.ProductID] = append(perProduct[recipe.ProductID], recipe)
	}

	required := map[uuid.UUID]numeric.Decimal{}
	for _, line := range lines {
		for _, recipe := range perProduct[line.ProductID] {
			need := recipe.QuantityRequired.Mul(numeric.FromInt(int64(line.Quantity)))
			required[recipe.RawMaterialID] = required[recipe.RawMaterialID].Add(need)
		}
	}

	return required, nil
}

// deductStock cuts the required materials and records the sale movement. It locks
// every material in ascending id order inside the caller's transaction.
//
// With allowShort false a dry shelf aborts the whole checkout. With allowShort
// true — the QRIS settlement path, where the money has already arrived — the
// shortage is reported and stock is clamped at zero instead of rolling the sale
// back.
func deductStock(ctx context.Context, tenantID, orderID uuid.UUID, required map[uuid.UUID]numeric.Decimal, allowShort bool) (bool, error) {
	if len(required) == 0 {
		return false, nil
	}

	ids := sortedMaterialIDs(required)

	locked, err := db.Select[models.RawMaterial](ctx,
		"select * from raw_materials where tenant_id = ? and id in (?) order by id asc for update",
		tenantID, db.In(ids),
	)
	if err != nil {
		return false, err
	}

	byID := map[uuid.UUID]models.RawMaterial{}
	for _, material := range locked {
		byID[material.ID] = material
	}

	var shortages []Shortage
	for _, id := range ids {
		material, ok := byID[id]
		if !ok {
			return false, MaterialNotFoundError{}
		}
		if required[id].Cmp(material.CurrentStock) > 0 {
			shortages = append(shortages, Shortage{
				Material:  material.Name,
				Required:  required[id],
				Available: material.CurrentStock,
			})
		}
	}
	if len(shortages) > 0 && !allowShort {
		return false, InsufficientStockError{Shortages: shortages}
	}

	now := date.Now(ctx)
	for _, id := range ids {
		balance := byID[id].CurrentStock.Sub(required[id])
		if balance.Sign() < 0 {
			balance = numeric.FromInt(0)
		}
		if _, err := db.Exec(ctx,
			"update raw_materials set current_stock = ?, updated_at = ? where id = ? and tenant_id = ?",
			balance, now, id, tenantID,
		); err != nil {
			return false, err
		}
		if err := RecordMovement(ctx, tenantID, id, models.MovementOrderSale, orderID, required[id].Neg(), balance, nil); err != nil {
			return false, err
		}
	}

	return len(shortages) > 0, nil
}

func createItems(ctx context.Context, orderID uuid.UUID, byProduct map[uuid.UUID]models.Product, lines []Line) ([]models.OrderItem, error) {
	items := make([]models.OrderItem, 0, len(lines))
	for _, line := range lines {
		product := byProduct[line.ProductID]
		item := models.OrderItem{
			OrderID:           orderID,
			ProductID:         product.ID,
			Quantity:          line.Quantity,
			UnitPriceSnapshot: product.SellingPrice,
			UnitHPPSnapshot:   product.HPPAmount,
		}
		if err := model.Create(ctx, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, nil
}

func findExternalOrder(ctx context.Context, tenantID uuid.UUID, input CheckoutInput) (CheckoutResult, bool, error) {
	if !input.Channel.IsOnline() || input.ExternalOrderID == nil || *input.ExternalOrderID == "" {
		return CheckoutResult{}, false, nil
	}

	order, err := db.SelectOne[models.Order](ctx,
		"select * from orders where tenant_id = ? and channel = ? and external_order_id = ?",
		tenantID, input.Channel, *input.ExternalOrderID,
	)
	if db.IsNotFound(err) {
		return CheckoutResult{}, false, nil
	}
	if err != nil {
		return CheckoutResult{}, false, err
	}

	items, err := db.Select[models.OrderItem](ctx, "select * from order_items where order_id = ?", order.ID)
	if err != nil {
		return CheckoutResult{}, false, err
	}

	return CheckoutResult{Order: order, Items: items}, true, nil
}

// maxPromoSubsidyPercent caps a server-side promo subsidy at half the gross, so
// an owner cannot zero out the shop's recorded payout with an arbitrary value.
const maxPromoSubsidyPercent = 50

// clampSubsidy keeps a client-supplied promo subsidy inside the range the order
// can actually honour: never negative, never above the configured share of the
// gross it discounts. The action is the last gate, so a caller that bypasses
// the handler's role check still cannot push the payout below half the sale.
func clampSubsidy(subsidy, gross numeric.Decimal) numeric.Decimal {
	zero := numeric.FromInt(0)
	if subsidy.Sign() < 0 {
		return zero
	}
	limit := percentOf(gross, numeric.FromInt(maxPromoSubsidyPercent))
	if subsidy.Cmp(limit) > 0 {
		return limit
	}

	return subsidy
}

func grossAmount(byProduct map[uuid.UUID]models.Product, lines []Line) numeric.Decimal {
	total := numeric.FromInt(0)
	for _, line := range lines {
		total = total.Add(byProduct[line.ProductID].SellingPrice.Mul(numeric.FromInt(int64(line.Quantity))))
	}

	return total
}

func percentOf(amount, pct numeric.Decimal) numeric.Decimal {
	return amount.Mul(pct).Div(numeric.FromInt(100), 2)
}

func lineProductIDs(lines []Line) []uuid.UUID {
	seen := map[uuid.UUID]struct{}{}
	var ids []uuid.UUID
	for _, line := range lines {
		if _, ok := seen[line.ProductID]; ok {
			continue
		}
		seen[line.ProductID] = struct{}{}
		ids = append(ids, line.ProductID)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })

	return ids
}

func sortedMaterialIDs(required map[uuid.UUID]numeric.Decimal) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(required))
	for id := range required {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })

	return ids
}

func orderNumber(channel models.Channel, now time.Time) string {
	prefix := map[models.Channel]string{
		models.ChannelDineIn:     "DI",
		models.ChannelTakeaway:   "TA",
		models.ChannelGoFood:     "GF",
		models.ChannelGrabFood:   "GB",
		models.ChannelShopeeFood: "SP",
	}

	return fmt.Sprintf("%s-%s-%04d", prefix[channel], now.Format("20060102-150405"), rand.IntN(10000))
}

// paymentMethodFor defaults the settlement method by channel when the caller
// didn't pick one: a terminal sale is cash, an online order settles off-drawer.
func paymentMethodFor(input CheckoutInput) models.PaymentMethod {
	if input.PaymentMethod != "" {
		return input.PaymentMethod
	}
	if input.Channel.IsOnline() {
		return models.PaymentOther
	}

	return models.PaymentCash
}
