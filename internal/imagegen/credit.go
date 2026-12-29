package imagegen

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// This ledger survives configuration restores. Only a confirmed balance starts a new epoch.
const LedgerSchema = `
CREATE TABLE IF NOT EXISTS image_budget (
    id TEXT PRIMARY KEY, month TEXT NOT NULL, amount INTEGER NOT NULL CHECK(amount>=0),
    state TEXT NOT NULL, model TEXT NOT NULL, quality TEXT NOT NULL, size TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS image_usage (
    id TEXT PRIMARY KEY, reserved INTEGER NOT NULL, calculated INTEGER,
    usage_json TEXT NOT NULL, request_id TEXT NOT NULL, recorded_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS image_credit (
    id INTEGER PRIMARY KEY CHECK(id=1), epoch TEXT NOT NULL, balance INTEGER NOT NULL,
    expires INTEGER NOT NULL, confirmed_at TEXT NOT NULL, provider_start TEXT NOT NULL,
    provider_baseline INTEGER NOT NULL, provider_total INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS image_credit_audit (
    seq INTEGER PRIMARY KEY, at TEXT NOT NULL, action TEXT NOT NULL, payload TEXT NOT NULL
);`

type CreditStatus struct {
	Enabled             bool   `json:"enabled"`
	Revision            string `json:"revision"`
	Epoch               string `json:"epoch"`
	ConfirmedUSD        string `json:"confirmedUSD"`
	RemainingUSD        string `json:"remainingUSD"`
	OccupiedUSD         string `json:"occupiedUSD"`
	PendingUSD          string `json:"pendingUSD"`
	ProviderBaselineUSD string `json:"providerBaselineUSD"`
	ProviderTotalUSD    string `json:"providerTotalUSD"`
	ProviderStartUTC    string `json:"providerStartUTC"`
	ConfirmedAt         string `json:"confirmedAt"`
	ExpiresAt           string `json:"expiresAt"`
	Expired             bool   `json:"expired"`
}
type CreditUpdate struct {
	Revision            string `json:"revision"`
	BalanceUSD          string `json:"balanceUSD"`
	ExpiresAt           string `json:"expiresAt"`
	ProviderStartUTC    string `json:"providerStartUTC"`
	ProviderBaselineUSD string `json:"providerBaselineUSD"`
	Confirm             bool   `json:"confirm"`
}
type CreditAdmin func(*CreditUpdate) (CreditStatus, error)

var RuntimeCreditAdmin CreditAdmin

const USD int64 = 1_000_000

func CreditDollars(n int64) string { return fmt.Sprintf("%d.%06d", n/USD, n%USD) }

var creditMoney = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]{1,6})?$`)
var providerMoney = regexp.MustCompile(`^-?[0-9]{1,12}(\.[0-9]{1,96})?([eE][+-]?[0-9]{1,4})?$`)

// The Costs API emits decimal zero as 0E-6176. Retain decimal precision without floats.
func ParseProviderUSD(s string) (*big.Rat, error) {
	if len(s) > 128 || !providerMoney.MatchString(s) {
		return nil, fmt.Errorf("官方费用金额格式无效")
	}
	value, ok := new(big.Rat).SetString(s)
	if !ok || new(big.Rat).Abs(value).Cmp(big.NewRat(1000000000, 1)) > 0 {
		return nil, fmt.Errorf("官方费用金额超出范围")
	}
	return value, nil
}

func ParseDollars(v string, max int64) (int64, error) {
	if len(v) > 20 || !creditMoney.MatchString(v) {
		return 0, fmt.Errorf("金额须为非负美元数字，最多6位小数")
	}
	parts := strings.SplitN(v, ".", 2)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || whole > max/USD {
		return 0, fmt.Errorf("金额超出范围")
	}
	fraction := int64(0)
	if len(parts) == 2 {
		fraction, _ = strconv.ParseInt(parts[1]+strings.Repeat("0", 6-len(parts[1])), 10, 64)
	}
	total := whole*USD + fraction
	if total > max {
		return 0, fmt.Errorf("金额超出范围")
	}
	return total, nil
}

type creditRecord struct {
	Epoch            string
	Balance, Expires int64
	At, Start        string
	Baseline, Total  int64
	Entries, Active  int64
}

func (c creditRecord) revision() string {
	b, _ := json.Marshal(c)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// The ledger is append-only. Include activity before the first confirmation too:
// an open balance form must not erase requests that started or finished meanwhile.
func readRecord(tx *sql.Tx) (creditRecord, error) {
	var c creditRecord
	err := tx.QueryRow("SELECT epoch,balance,expires,confirmed_at,provider_start,provider_baseline,provider_total FROM image_credit WHERE id=1").Scan(&c.Epoch, &c.Balance, &c.Expires, &c.At, &c.Start, &c.Baseline, &c.Total)
	if err != nil && err != sql.ErrNoRows {
		return c, err
	}
	if err == nil && (c.Epoch == "" || c.Balance < 0 || c.Balance > 100000*USD || c.Baseline < 0 || c.Total < c.Baseline || c.Total > 100000*USD) {
		return c, fmt.Errorf("额度记录异常，已暂停画图")
	}
	err = tx.QueryRow("SELECT COUNT(*), COUNT(CASE WHEN state='reserved' THEN 1 END) FROM image_budget").Scan(&c.Entries, &c.Active)
	return c, err
}

// ReadBudget and the reservation insert share one SQLite transaction. A concurrent
// writer can invalidate that transaction, but cannot admit against a stale epoch.
func ReadBudget(tx *sql.Tx, month string, limit int64, now time.Time) (BudgetStatus, error) {
	c, err := readRecord(tx)
	if err != nil {
		return BudgetStatus{}, err
	}
	return c.budget(tx, month, limit, now)
}

func (c creditRecord) budget(tx *sql.Tx, month string, limit int64, now time.Time) (BudgetStatus, error) {
	out := BudgetStatus{Month: month, Timezone: "Asia/Shanghai"}
	if c.Epoch != "" {
		out.Month, out.Timezone, limit = c.Epoch, "", c.Balance
	}
	var completed, pending, usage, invalid int64
	err := tx.QueryRow(`SELECT COUNT(*), COUNT(CASE WHEN b.state!='completed' THEN 1 END),
        COALESCE(SUM(CASE WHEN b.state='completed' THEN b.amount ELSE 0 END),0),
        COALESCE(SUM(CASE WHEN b.state!='completed' THEN b.amount ELSE 0 END),0),
        COUNT(u.calculated), COALESCE(SUM(u.calculated),0),
        COUNT(CASE WHEN b.amount<0 OR b.amount>? THEN 1 END)
        FROM image_budget b LEFT JOIN image_usage u ON u.id=b.id WHERE b.month=?`, 100000*USD, out.Month).
		Scan(&out.Requests, &out.Uncertain, &completed, &pending, &out.UsageRequests, &usage, &invalid)
	if err != nil {
		return out, err
	}
	if invalid != 0 {
		return out, fmt.Errorf("预算记录异常")
	}
	// Billed costs overlap completed work. Only unresolved reservations add to both.
	occupied := max(completed, c.Total-c.Baseline) + pending
	expired := c.Epoch != "" && now.Unix() >= c.Expires
	out.Stopped = expired || occupied >= limit
	if !out.Stopped {
		out.Available = limit - occupied
	}
	out.ChargedUSD = CreditDollars(occupied)
	out.RemainingUSD = CreditDollars(out.Available)
	out.UncertainUSD = CreditDollars(pending)
	out.UsageCostUSD = CreditDollars(usage)
	if c.Epoch != "" {
		out.Credit = &CreditStatus{
			Enabled: true, Revision: c.revision(), Epoch: c.Epoch,
			ConfirmedUSD: CreditDollars(c.Balance), RemainingUSD: out.RemainingUSD,
			OccupiedUSD: out.ChargedUSD, PendingUSD: out.UncertainUSD,
			ProviderBaselineUSD: CreditDollars(c.Baseline), ProviderTotalUSD: CreditDollars(c.Total),
			ProviderStartUTC: c.Start, ConfirmedAt: c.At,
			ExpiresAt: time.Unix(c.Expires, 0).UTC().Format(time.RFC3339), Expired: expired,
		}
	}
	return out, nil
}

func creditView(tx *sql.Tx, now time.Time) (CreditStatus, error) {
	c, err := readRecord(tx)
	if err != nil {
		return CreditStatus{}, err
	}
	if c.Epoch == "" {
		return CreditStatus{Revision: c.revision()}, nil
	}
	current, err := c.budget(tx, "", 0, now)
	if err != nil {
		return CreditStatus{}, err
	}
	return *current.Credit, nil
}

func ReadCredit(db *sql.DB, now time.Time) (CreditStatus, error) {
	tx, err := db.Begin()
	if err != nil {
		return CreditStatus{}, err
	}
	defer tx.Rollback()
	return creditView(tx, now)
}

func commitCredit(tx *sql.Tx, now time.Time) (CreditStatus, error) {
	view, err := creditView(tx, now)
	if err != nil {
		return CreditStatus{}, err
	}
	if err = tx.Commit(); err != nil {
		return CreditStatus{}, err
	}
	return view, nil
}

func ConfirmCredit(db *sql.DB, u CreditUpdate, now time.Time) (CreditStatus, error) {
	empty := CreditStatus{}
	balance, e := ParseDollars(u.BalanceUSD, 100000*USD)
	if e != nil {
		return empty, e
	}
	baseline, e := ParseDollars(u.ProviderBaselineUSD, 100000*USD)
	if e != nil {
		return empty, e
	}
	expires, e := time.Parse(time.RFC3339, u.ExpiresAt)
	if e != nil || expires.Unix() <= now.Unix() || expires.After(now.AddDate(1, 0, 0)) {
		return empty, fmt.Errorf("请填写未来一年内的额度到期时间（含时区）")
	}
	start, e := time.Parse("2006-01-02", u.ProviderStartUTC)
	if e != nil || start.After(now) || !u.Confirm {
		return empty, fmt.Errorf("须确认实际余额及官方费用核对起始UTC日期")
	}
	tx, e := db.Begin()
	if e != nil {
		return empty, e
	}
	defer tx.Rollback()
	old, e := readRecord(tx)
	if e != nil {
		return empty, e
	}
	if old.Active != 0 {
		return empty, fmt.Errorf("仍有绘图处理中，等待结束后再确认余额")
	}
	if old.revision() != u.Revision {
		return empty, fmt.Errorf("额度或绘图记录已变化，请重新读取")
	}
	var nonce [16]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return empty, e
	}
	epoch := "credit_" + hex.EncodeToString(nonce[:])
	at := now.UTC().Format(time.RFC3339Nano)
	payload, _ := json.Marshal(map[string]any{"previous": old, "update": u, "epoch": epoch})
	if _, e = tx.Exec(`INSERT INTO image_credit_audit(at,action,payload) VALUES(?,'confirm',?)`, at, string(payload)); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(`INSERT OR REPLACE INTO image_credit(id,epoch,balance,expires,confirmed_at,provider_start,provider_baseline,provider_total) VALUES(1,?,?,?,?,?,?,?)`, epoch, balance, expires.Unix(), at, u.ProviderStartUTC, baseline, baseline); e != nil {
		return empty, e
	}
	return commitCredit(tx, now)
}

// An explicit cost reconciliation can only reduce headroom, never grant credit.
func ReconcileCredit(db *sql.DB, epoch, totalUSD string, now time.Time) (CreditStatus, error) {
	total, e := ParseDollars(totalUSD, 100000*USD)
	if e != nil {
		return CreditStatus{}, e
	}
	tx, e := db.Begin()
	if e != nil {
		return CreditStatus{}, e
	}
	defer tx.Rollback()
	r, e := tx.Exec(`UPDATE image_credit SET provider_total=MAX(provider_total,?) WHERE id=1 AND epoch=? AND ?>=provider_baseline`, total, epoch, total)
	if e != nil {
		return CreditStatus{}, e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return CreditStatus{}, fmt.Errorf("额度基准已变化或费用范围不一致")
	}
	payload, _ := json.Marshal(map[string]string{"epoch": epoch, "providerTotalUSD": totalUSD})
	if _, e = tx.Exec(`INSERT INTO image_credit_audit(at,action,payload) VALUES(?,'reconcile',?)`, now.UTC().Format(time.RFC3339Nano), string(payload)); e != nil {
		return CreditStatus{}, e
	}
	return commitCredit(tx, now)
}
