//go:build ignore

// Read-only organization cost preview. Only an explicit -apply reconciles credit.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	core "github.com/FloatTech/ZeroBot-Plugin/internal/imagegen"
	sqlite "github.com/FloatTech/sqlite"
)

type credentials struct{ Key, ProxyURL string }

func readCredentials() (credentials, error) {
	d, err := sql.Open(sqlite.DriverName, "file:.local/admin/image-costs.sqlite?mode=ro")
	if err != nil {
		return credentials{}, fmt.Errorf("费用配置不可读")
	}
	defer d.Close()
	var raw string
	if err = d.QueryRow("SELECT config FROM settings WHERE id=1").Scan(&raw); err != nil {
		return credentials{}, fmt.Errorf("费用配置不可读")
	}
	var c credentials
	if json.Unmarshal([]byte(raw), &c) != nil || c.Key == "" {
		return credentials{}, fmt.Errorf("尚未配置费用查询 Admin Key")
	}
	return c, nil
}

func main() {
	apply := flag.Bool("apply", false, "按组织累计费用更新已确认额度，默认只查询并写入本地报告")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if e := audit(*apply, core.OrganizationCosts); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

func audit(apply bool, query func(context.Context, *http.Client, string, time.Time, time.Time) (string, error)) error {
	mode := "ro"
	if apply {
		mode = "rw"
	}
	ledger, e := sql.Open(sqlite.DriverName, "file:data/aiimage/aiimage.db.budget.sqlite?mode="+mode)
	if e != nil {
		return fmt.Errorf("额度账本不可读")
	}
	defer ledger.Close()
	status, e := core.ReadCredit(ledger, time.Now())
	if e != nil {
		return fmt.Errorf("额度账本不可读，请检查路径与程序版本")
	}
	if !status.Enabled {
		return fmt.Errorf("尚未确认实际额度基准")
	}
	c, e := readCredentials()
	if e != nil {
		return e
	}
	client, e := core.NewCostClient(c.ProxyURL)
	if e != nil {
		return e
	}
	defer client.CloseIdleConnections()
	start, e := time.Parse("2006-01-02", status.ProviderStartUTC)
	if e != nil {
		return fmt.Errorf("费用起始日期无效")
	}
	end := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	amount, e := query(ctx, client, c.Key, start, end)
	if e != nil {
		return e
	}
	if apply {
		current, err := readCredentials()
		if err != nil || c != current {
			return fmt.Errorf("查询期间费用配置已变化，额度未调整")
		}
		status, e = core.ReconcileCredit(ledger, status.Epoch, amount, time.Now())
		if e != nil {
			return e
		}
	}
	result := map[string]any{"checkedAt": time.Now().UTC().Format(time.RFC3339), "applied": apply, "scope": "whole organization, all cost line items", "providerStartUTC": status.ProviderStartUTC, "providerEndExclusiveUTC": end.Format(time.RFC3339), "providerTotalUSD": amount, "credit": status, "accountBalanceLiveAPI": false}
	b, _ := json.MarshalIndent(result, "", "  ")
	if e = os.MkdirAll(".local/image-budget-audit", 0700); e != nil {
		return e
	}
	if e = os.WriteFile(".local/image-budget-audit/actual-credit-latest.json", b, 0600); e != nil {
		return e
	}
	fmt.Println(string(b))
	return nil
}
