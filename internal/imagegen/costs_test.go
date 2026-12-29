package imagegen

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type syntheticCosts func(*http.Request) (*http.Response, error)

func (f syntheticCosts) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func costsResponse(s string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(s))}
}

func TestOrganizationCostsScopeAndMicroDollarRounding(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(48 * time.Hour)
	calls := 0
	client := &http.Client{Transport: syntheticCosts(func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if r.URL.Scheme != "https" || r.URL.Host != "api.openai.com" || r.URL.Path != "/v1/organization/costs" ||
			q.Has("project_ids") || q.Has("api_key_ids") || len(q["group_by"]) != 1 || q.Get("group_by") != "line_item" ||
			r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Fatal("unexpected billing scope")
		}
		if calls == 1 {
			return costsResponse(fmt.Sprintf(`{"data":[{"start_time":%d,"end_time":%d,"results":[{"line_item":"gpt-image-example","amount":{"currency":"usd","value":0.0081921}},{"line_item":"other","amount":{"currency":"usd","value":0.1}}]}],"has_more":true,"next_page":"next"}`, start.Unix(), start.Add(24*time.Hour).Unix())), nil
		}
		if calls != 2 || q.Get("page") != "next" {
			t.Fatal("missing page")
		}
		return costsResponse(fmt.Sprintf(`{"data":[{"start_time":%d,"end_time":%d,"results":[{"amount":{"currency":"usd","value":0.0000002}},{"amount":{"currency":"usd","value":0E-6176}}]}],"has_more":false}`, start.Add(24*time.Hour).Unix(), end.Unix())), nil
	})}
	got, err := OrganizationCosts(context.Background(), client, "synthetic", start, end)
	if err != nil || got != "0.108193" || calls != 2 {
		t.Fatal(got, err, calls)
	}
	if _, _, err = ProjectImageCosts(context.Background(), client, "synthetic", "", "", start, end); err == nil || calls != 2 {
		t.Fatal("missing project broadened query")
	}
}

func TestOrganizationCostsRejectInvalidOrPartialReports(t *testing.T) {
	start := time.Unix(86400, 0).UTC()
	end := start.Add(24 * time.Hour)
	const valid = `{"data":[{"start_time":86400,"end_time":172800,"results":[{"amount":{"currency":"usd","value":1.3}}]}],"has_more":false}`
	for name, raw := range map[string]string{
		"truncated":      strings.TrimSuffix(valid, `,"has_more":false}`) + "}",
		"incomplete":     strings.Replace(valid, "false", "true", 1),
		"unset":          `{"data":[],"has_more":false}`,
		"empty":          strings.Replace(valid, "results", "missing", 1),
		"wrong time":     strings.Replace(valid, "172800", "86400", 1),
		"out of range":   strings.Replace(valid, "86400", "1", 1),
		"wrong currency": strings.Replace(valid, "usd", "eur", 1),
		"negative":       strings.Replace(valid, "1.3", "-0.0000001", 1),
		"invalid amount": strings.Replace(valid, "1.3", "1e9999", 1),
		"repeated":       strings.Replace(valid, "false", `true,"next_page":"same"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			client := &http.Client{Transport: syntheticCosts(func(*http.Request) (*http.Response, error) { return costsResponse(raw), nil })}
			amount, err := OrganizationCosts(context.Background(), client, "synthetic", start, end)
			if err == nil || amount != "" || strings.Contains(err.Error(), "synthetic") {
				t.Fatal(amount, err)
			}
		})
	}
}

func TestCostClientRejectsCredentialProxyAndRedirects(t *testing.T) {
	if _, err := NewCostClient("http://user:private@localhost:1234"); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("credentialed proxy")
	}
	c, err := NewCostClient("")
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseIdleConnections()
	if c.CheckRedirect == nil || c.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("must reject redirects")
	}
}
