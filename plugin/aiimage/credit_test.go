package aiimage

import (
	"strings"
	"testing"
	"time"

	core "github.com/FloatTech/ZeroBot-Plugin/internal/imagegen"
)

func TestActualCreditNoCalendarResetExpiryAndReconcile(t *testing.T) {
	s := budgetFixture(t, "100", "0.1")
	db, e := s.ledger()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	now := time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)
	v, e := core.ReadCredit(db, now)
	if e != nil {
		t.Fatal(e)
	}
	v, e = core.ConfirmCredit(db, core.CreditUpdate{Revision: v.Revision, BalanceUSD: "0.35", ExpiresAt: "2026-11-08T00:00:00+08:00", ProviderStartUTC: "2026-10-08", ProviderBaselineUSD: "1.25", Confirm: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	_, _, _, _, entry, e := s.reserve("cat", now)
	if e != nil {
		t.Fatal(e)
	}
	if entry.Month != v.Epoch {
		t.Fatal("not credit epoch")
	}
	b, e := s.budgetLocked(now.AddDate(0, 1, 0), 100*usd)
	if e != nil || !b.Stopped || b.RemainingUSD != "0.000000" {
		t.Fatal("expired refill", b, e)
	}
	b, e = s.budgetLocked(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), 100*usd)
	if e != nil || b.RemainingUSD != "0.250000" {
		t.Fatal("calendar reset", b, e)
	}
	if e = s.finish(entry, true); e != nil {
		t.Fatal(e)
	}
	v, e = core.ReconcileCredit(db, v.Epoch, "1.45", now)
	if e != nil || v.RemainingUSD != "0.150000" {
		t.Fatal("provider delta double counted", v, e)
	}
	v, e = core.ReconcileCredit(db, v.Epoch, "1.35", now)
	if e != nil || v.RemainingUSD != "0.150000" {
		t.Fatal("lower delayed report increased balance", v, e)
	}
	_, _, _, _, second, e := s.reserve("cat", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, _, _, _, e = s.reserve("cat", now); e == nil {
		t.Fatal("over credit admitted")
	}
	if _, e = core.ConfirmCredit(db, core.CreditUpdate{Revision: v.Revision, BalanceUSD: "100", ExpiresAt: "2026-12-08T00:00:00+08:00", ProviderStartUTC: "2026-10-08", ProviderBaselineUSD: "1.45", Confirm: true}, now); e == nil {
		t.Fatal("rebase during in-flight")
	}
	if e = s.finish(second, false); e != nil {
		t.Fatal(e)
	}
	v, e = core.ReadCredit(db, now)
	if e != nil {
		t.Fatal(e)
	}
	v, e = core.ConfirmCredit(db, core.CreditUpdate{Revision: v.Revision, BalanceUSD: "100", ExpiresAt: "2026-12-08T00:00:00+08:00", ProviderStartUTC: "2026-10-08", ProviderBaselineUSD: "1.45", Confirm: true}, now)
	if e != nil || v.RemainingUSD != "100.000000" {
		t.Fatal(v, e)
	}
}

func TestCreditRejectsStaleConfirmationAfterGeneration(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		s := budgetFixture(t, "1", "0.1")
		db, err := s.ledger()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		now := time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC)
		view, err := core.ReadCredit(db, now)
		if err != nil {
			t.Fatal(err)
		}
		update := core.CreditUpdate{Revision: view.Revision, BalanceUSD: "1", ExpiresAt: "2026-12-01T00:00:00Z", ProviderStartUTC: "2026-11-01", ProviderBaselineUSD: "0", Confirm: true}
		if enabled {
			view, err = core.ConfirmCredit(db, update, now)
			if err != nil {
				t.Fatal(err)
			}
			update.Revision = view.Revision
		}
		_, _, _, _, entry, err := s.reserve("synthetic", now)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.finish(entry, true); err != nil {
			t.Fatal(err)
		}
		if _, err = core.ConfirmCredit(db, update, now); err == nil || !strings.Contains(err.Error(), "重新读取") {
			t.Errorf("credit enabled=%v: old form accepted or wrong error: %v", enabled, err)
		}
		state, err := s.budgetLocked(now, 1000000)
		if err != nil || state.RemainingUSD != "0.900000" {
			t.Errorf("credit enabled=%v: remaining %s, want 0.900000 (%v)", enabled, state.RemainingUSD, err)
		}
	}
}

func TestCreditConfirmationValidationAndAudit(t *testing.T) {
	s := budgetFixture(t, "0", "0.1")
	db, err := s.ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	view, err := core.ReadCredit(db, now)
	if err != nil {
		t.Fatal(err)
	}
	u := core.CreditUpdate{Revision: view.Revision, BalanceUSD: "0.3", ExpiresAt: "2026-11-02T00:00:00+08:00", ProviderStartUTC: "2026-11-01", ProviderBaselineUSD: "1", Confirm: true}
	for _, change := range []func(*core.CreditUpdate){
		func(v *core.CreditUpdate) { v.Confirm = false },
		func(v *core.CreditUpdate) { v.Revision = "" },
		func(v *core.CreditUpdate) { v.BalanceUSD = "-1" },
		func(v *core.CreditUpdate) { v.ProviderBaselineUSD = "100000.000001" },
		func(v *core.CreditUpdate) { v.BalanceUSD = "0.0000001" },
		func(v *core.CreditUpdate) { v.ExpiresAt = "2026-11-01T12:00:00Z" },
		func(v *core.CreditUpdate) { v.ExpiresAt = "2026-11-02T12:00:00" },
		func(v *core.CreditUpdate) { v.ExpiresAt = "2027-11-02T12:00:00Z" },
		func(v *core.CreditUpdate) { v.ProviderStartUTC = "2026-11-02" },
	} {
		bad := u
		change(&bad)
		if _, err := core.ConfirmCredit(db, bad, now); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	first, err := core.ConfirmCredit(db, u, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, _, err = s.reserve("expired", now.Add(4*time.Hour)); err == nil || !strings.Contains(err.Error(), "到期") {
		t.Fatal("not stopped precisely at expiry", err)
	}
	if _, err = core.ReconcileCredit(db, first.Epoch, "0.90", now); err == nil {
		t.Fatal("accepted report below baseline")
	}
	u.Revision = first.Revision
	u.BalanceUSD = "0"
	second, err := core.ConfirmCredit(db, u, now)
	if err != nil || second.Epoch == first.Epoch {
		t.Fatal(err)
	}
	if _, _, _, _, _, err = s.reserve("zero", now); err == nil {
		t.Fatal("zero credit admitted")
	}
	if _, err = core.ReconcileCredit(db, first.Epoch, "1.2", now); err == nil {
		t.Fatal("old report changed new balance")
	}
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM image_credit_audit").Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}

func TestCreditConcurrentAdmissionAndUncertainCosts(t *testing.T) {
	s := budgetFixture(t, "0", "0.1")
	db, err := s.ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	view, err := core.ReadCredit(db, now)
	if err != nil {
		t.Fatal(err)
	}
	view, err = core.ConfirmCredit(db, core.CreditUpdate{Revision: view.Revision, BalanceUSD: "0.35", ExpiresAt: "2026-12-01T00:00:00Z", ProviderStartUTC: "2026-11-01", ProviderBaselineUSD: "1", Confirm: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan budgetEntry, 12)
	for i := 0; i < cap(results); i++ {
		go func() {
			_, _, _, _, entry, e := s.reserve("synthetic", now)
			if e != nil {
				entry = budgetEntry{}
			}
			results <- entry
		}()
	}
	var admitted []budgetEntry
	for i := 0; i < cap(results); i++ {
		if entry := <-results; entry.ID != "" {
			admitted = append(admitted, entry)
		}
	}
	if len(admitted) != 3 {
		t.Fatalf("admitted %d", len(admitted))
	}
	if err = s.finish(admitted[0], false); err != nil {
		t.Fatal(err)
	}
	if err = s.finish(admitted[1], true); err != nil {
		t.Fatal(err)
	}
	if _, err = core.ReconcileCredit(db, view.Epoch, "1.12", now); err != nil {
		t.Fatal(err)
	}
	budget, err := s.budgetLocked(now, 0)
	if err != nil || budget.RemainingUSD != "0.030000" || budget.UncertainUSD != "0.200000" || budget.Uncertain != 2 || budget.Requests != 3 {
		t.Fatal(budget, err)
	}
}

func TestCreditUsesMeasuredAmountWithoutDoubleCounting(t *testing.T) {
	s := budgetFixture(t, "0", "0.1")
	db, err := s.ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	current, err := core.ReadCredit(db, now)
	if err != nil {
		t.Fatal(err)
	}
	credit, err := core.ConfirmCredit(db, core.CreditUpdate{Revision: current.Revision, BalanceUSD: "0.5", ExpiresAt: "2026-12-01T00:00:00Z", ProviderStartUTC: "2026-11-01", ProviderBaselineUSD: "1", Confirm: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _, entry, err := s.reserve("synthetic", now)
	if err != nil {
		t.Fatal(err)
	}
	cfg := imageConfig{ModelName: "gpt-image-2.6-sunburst", APIURL: "https://api.openai.com/v1/images/generations"}
	usage := observedUsage(usageSample)
	usage.Quality = "high"
	if _, err = s.finishUsage(entry, true, cfg, "openai", usage); err != nil {
		t.Fatal(err)
	}
	if _, err = core.ReconcileCredit(db, credit.Epoch, "1.061102", now); err != nil {
		t.Fatal(err)
	}
	v, err := s.budgetLocked(now, 0)
	if err != nil || v.UsageRequests != 1 || v.UsageCostUSD != "0.061102" || v.RemainingUSD != "0.438898" || v.Credit == nil || v.Credit.RemainingUSD != v.RemainingUSD {
		t.Fatal(v, err)
	}
}
