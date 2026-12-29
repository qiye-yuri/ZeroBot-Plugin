package aiimage

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Pointers distinguish an explicit zero from a missing counter.
type imageUsage struct {
	Input   *int64 `json:"input_tokens"`
	Output  *int64 `json:"output_tokens"`
	Total   *int64 `json:"total_tokens"`
	Details *struct {
		Text  *int64 `json:"text_tokens"`
		Image *int64 `json:"image_tokens"`
	} `json:"input_tokens_details"`
	OutputDetails *struct {
		Text  *int64 `json:"text_tokens"`
		Image *int64 `json:"image_tokens"`
	} `json:"output_tokens_details"`
}
type usageObservation struct {
	GIFs           []gifInfo
	Quality        string
	Counters       []imageUsage
	Incomplete     bool
	RequestID      string
	Stream         bool
	Count, Partial int
}

var usageRequestID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,200}$`)

// Accept only typed counters. Malformed usage never discards a valid picture.
func (o *usageObservation) capture(raw json.RawMessage) {
	if o == nil || len(raw) == 0 {
		return
	}
	var u *imageUsage
	if json.Unmarshal(raw, &u) != nil || u == nil {
		o.Incomplete = true
		return
	}
	o.Counters = append(o.Counters, *u)
}

func (o *usageObservation) cost(c imageConfig, mode string) (int64, bool) {
	if o == nil || o.Incomplete || len(o.Counters) != 1 || mode != "openai" || !officialEndpoint(c.APIURL) {
		return 0, false
	}
	// Multi-image streams and preview accounting are not unambiguously attributable.
	if o.Stream && (o.Count != 1 || o.Partial != 0) {
		return 0, false
	}
	family := modelFamily(c.ModelName)
	if family != "gpt-image-2.6" && family != "gpt-image-2.5" && family != "gpt-image-2" {
		return 0, false
	}

	// Low/medium/auto 2.6 usage billing needs live verification; keep reserve meanwhile.
	if family == "gpt-image-2.6" && o.Quality != "high" && o.Quality != "xhigh" && o.Quality != "max" {
		return 0, false
	}
	u := o.Counters[0]
	if u.Input == nil || u.Output == nil || u.Total == nil || u.Details == nil || u.Details.Text == nil || u.Details.Image == nil {
		return 0, false
	}
	for _, n := range []*int64{u.Input, u.Output, u.Total, u.Details.Text, u.Details.Image} {
		if *n < 0 || *n > 1000000000 {
			return 0, false
		}
	}
	if *u.Output == 0 || *u.Input != *u.Details.Text+*u.Details.Image || *u.Total != *u.Input+*u.Output {
		return 0, false
	}
	if u.OutputDetails != nil && (u.OutputDetails.Text == nil || u.OutputDetails.Image == nil || *u.OutputDetails.Text != 0 || *u.OutputDetails.Image != *u.Output) {
		return 0, false
	}
	amount := *u.Details.Text*5 + *u.Details.Image*8 + *u.Output*30
	if amount == 0 || amount > 100000*usd {
		return 0, false
	}
	return amount, true
}

// Store counters with the original reservation; settle only complete, validated success.
func (s *storage) finishUsage(entry budgetEntry, success bool, cfg imageConfig, mode string, observation *usageObservation) (string, error) {
	s.Lock()
	defer s.Unlock()
	db, e := s.ledger()
	if e != nil {
		return "", e
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	state := "uncertain"
	if success {
		state = "completed"
	}
	amount, known := observation.cost(cfg, mode)
	known = known && success
	charged := entry.Amount
	if known {
		charged = amount
	}
	raw := "[]"
	requestID := ""
	if observation != nil {
		if len(observation.Counters) > 0 {
			b, err := json.Marshal(observation.Counters)
			if err != nil {
				return "", err
			}
			raw = string(b)
		}
		requestID = observation.RequestID
		if !usageRequestID.MatchString(requestID) || (cfg.APIKey != "" && strings.Contains(requestID, cfg.APIKey)) {
			requestID = ""
		}
	}
	r, e := tx.Exec(`UPDATE image_budget SET amount=?,state=? WHERE id=? AND state='reserved'`, charged, state, entry.ID)
	if e != nil {
		return "", e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return "", fmt.Errorf("预算结算状态冲突，未重复结算")
	}
	var calculated any
	if known {
		calculated = amount
	}
	_, e = tx.Exec(`INSERT INTO image_usage(id,reserved,calculated,usage_json,request_id,recorded_at) VALUES(?,?,?,?,?,?)`, entry.ID, entry.Amount, calculated, raw, requestID, time.Now().UTC().Format(time.RFC3339Nano))
	if e != nil {
		return "", e
	}
	if e = tx.Commit(); e != nil {
		return "", e
	}
	if known {
		u := observation.Counters[0]
		return fmt.Sprintf("用量（Token）文字输入 %d / 图片输入 %d / 输出 %d\n按用量估算 $%s，原预留 $%s。实际费用以服务商账单为准。", *u.Details.Text, *u.Details.Image, *u.Output, dollars(amount), dollars(entry.Amount)), nil
	}
	return "无法按用量可靠计价，保留预算预留 $" + dollars(entry.Amount), nil
}
