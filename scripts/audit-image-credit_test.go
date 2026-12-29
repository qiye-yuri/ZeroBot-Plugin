//go:build ignore

package main

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"os"
	"testing"
	"time"

	core "github.com/FloatTech/ZeroBot-Plugin/internal/imagegen"
	sqlite "github.com/FloatTech/sqlite"
)

func TestAuditPreviewApplyAndCredentialChange(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, dir := range []string{"data/aiimage", ".local/admin"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	open := func(path string, schema string) *sql.DB {
		db, err := sql.Open(sqlite.DriverName, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		if _, err = db.Exec(schema); err != nil {
			t.Fatal(err)
		}
		return db
	}
	const path = "data/aiimage/aiimage.db.budget.sqlite"
	ledger := open(path, core.LedgerSchema)
	config := open(".local/admin/image-costs.sqlite", `CREATE TABLE settings(id INTEGER PRIMARY KEY,config TEXT);
        INSERT INTO settings VALUES(1,'{"key":"synthetic-billing","projectID":"proj_example"}')`)
	now := time.Now().UTC()
	state, err := core.ReadCredit(ledger, now)
	if err != nil {
		t.Fatal(err)
	}
	start := now.Add(-24 * time.Hour).Format("2006-01-02")
	_, err = core.ConfirmCredit(ledger, core.CreditUpdate{Revision: state.Revision, Confirm: true, BalanceUSD: "1", ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339), ProviderStartUTC: start, ProviderBaselineUSD: "0.1"}, now)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	query := func(_ context.Context, client *http.Client, key string, from, to time.Time) (string, error) {
		if key != "synthetic-billing" || client.CheckRedirect == nil || from.Format("2006-01-02") != start || to.Hour() != 0 || !to.After(now) {
			t.Fatal("wrong scope or credential")
		}
		return "0.350000", nil
	}
	if err = audit(false, query); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("preview changed ledger", err)
	}
	report, err := os.ReadFile(".local/image-budget-audit/actual-credit-latest.json")
	if err != nil || bytes.Contains(report, []byte("synthetic-billing")) || !bytes.Contains(report, []byte(`"applied": false`)) {
		t.Fatal("invalid preview report", err)
	}
	if err = audit(true, query); err != nil {
		t.Fatal(err)
	}
	state, err = core.ReadCredit(ledger, now)
	if err != nil || state.RemainingUSD != "0.750000" {
		t.Fatal(state, err)
	}
	err = audit(true, func(context.Context, *http.Client, string, time.Time, time.Time) (string, error) {
		if _, e := config.Exec(`UPDATE settings SET config='{"key":"different-organization"}'`); e != nil {
			t.Fatal(e)
		}
		return "1.000000", nil
	})
	if err == nil {
		t.Fatal("applied after credential change")
	}
	final, err := core.ReadCredit(ledger, now)
	if err != nil || final.Revision != state.Revision {
		t.Fatal("ledger changed", err)
	}
}
