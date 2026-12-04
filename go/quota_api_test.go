package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type quotaFakeSender struct {
	summary []byte
	balance []byte
	used    []byte
	lastUse []byte
}

func (f *quotaFakeSender) Do(req pluginapi.HTTPRequest) (pluginapi.HTTPResponse, error) {
	switch {
	case contains(req.URL, quotaSummaryPath):
		return pluginapi.HTTPResponse{StatusCode: 200, Body: f.summary}, nil
	case contains(req.URL, cardBalancePath):
		return pluginapi.HTTPResponse{StatusCode: 200, Body: f.balance}, nil
	case contains(req.URL, cardUsePath):
		f.lastUse = req.Body
		return pluginapi.HTTPResponse{StatusCode: 200, Body: f.used}, nil
	default:
		return pluginapi.HTTPResponse{StatusCode: 404, Body: []byte(`{}`)}, nil
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func testCredentialJSON(t *testing.T) []byte {
	t.Helper()
	c := credential{
		Type:     credentialProvider,
		Cookies:  map[string]string{"sessionid": "s", "ttwid": "t"},
		DeviceID: "7000000000000000",
		WebID:    "7600000000000000000",
		FP:       "verify_x",
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestMergeQuotaAPIWindowsAndCards(t *testing.T) {
	summary := []byte(`{"code":0,"data":{"member_info":{"hasActiveSubscription":true},"current_subscription":{"status":4,"display":{"product_name":"个人订阅"}},"window_limit_section":{"window_limit_groups":[{"display":{"title":"滚动用量"},"window_limits":[{"start_time":1700000000,"end_time":1700018000,"used_amount":2,"total_amount":10,"unit":"次"},{"start_time":1700000000,"end_time":1700604800,"used_amount":30,"total_amount":100,"unit":"次"}]}]}}}`)
	balance := []byte(`{"code":0,"data":{"available_count":2,"available_count_by_card_key":{"pc_quota_reset_card":1,"quota_reset_card":1},"has_available_card":true}}`)
	sender := &quotaFakeSender{summary: summary, balance: balance}
	local := pluginapi.QuotaFetchResponse{}
	out := mergeQuotaAPI(pluginapi.QuotaFetchRequest{StorageJSON: testCredentialJSON(t)}, sender, local)
	if out.Subscription == nil || out.Subscription.Plan != "个人订阅" {
		t.Fatalf("unexpected subscription: %+v", out.Subscription)
	}
	if len(out.Groups) != 1 || out.Groups[0].DisplayName != "" {
		t.Fatalf("expected single unnamed standard window group, got %+v", out.Groups)
	}
	var sawFiveHour, sawSevenDay bool
	for _, bucket := range out.Groups[0].Buckets {
		switch bucket.Window {
		case windowFiveHour:
			sawFiveHour = true
			if bucket.RemainingFraction < 0.79 || bucket.RemainingFraction > 0.81 {
				t.Fatalf("unexpected 5h fraction: %v", bucket.RemainingFraction)
			}
			if bucket.ResetTime == "" {
				t.Fatal("5h bucket should carry reset time")
			}
		case windowSevenDay:
			sawSevenDay = true
			if bucket.RemainingFraction < 0.69 || bucket.RemainingFraction > 0.71 {
				t.Fatalf("unexpected 7d fraction: %v", bucket.RemainingFraction)
			}
			if !strings.Contains(bucket.Description, "可用重置卡 2 张（PC 1 / 通用 1）") {
				t.Fatalf("expected reset card note in description, got %q", bucket.Description)
			}
		}
	}
	if !sawFiveHour || !sawSevenDay {
		t.Fatalf("missing buckets: 5h=%v 7d=%v %+v", sawFiveHour, sawSevenDay, out.Groups)
	}
	if len(out.Summary) != 0 {
		t.Fatalf("expected no duplicate summary metrics, got %+v", out.Summary)
	}
}

func TestMergeQuotaAPIMonthlyQuotaWithoutStartTime(t *testing.T) {
	summary := []byte(`{"code":0,"data":{"member_info":{"hasActiveSubscription":true},"current_subscription":{"status":3,"display":{"product_name":"个人订阅"}},"window_limit_section":{"window_limit_groups":[{"feature_group":"monthly_quota","window_limits":[{"start_time":0,"end_time":1798356503290,"used_amount":"1,474","total_amount":"9,000","used_percent":16,"window_type":4}]}]}}}`)
	balance := []byte(`{"code":0,"data":{"available_count":0,"available_count_by_card_key":{"pc_quota_reset_card":0,"quota_reset_card":0},"has_available_card":false,"hide_entry":false}}`)
	sender := &quotaFakeSender{summary: summary, balance: balance}
	out := mergeQuotaAPI(pluginapi.QuotaFetchRequest{StorageJSON: testCredentialJSON(t)}, sender, pluginapi.QuotaFetchResponse{})
	if len(out.Groups) != 1 || out.Groups[0].DisplayName != "" || len(out.Groups[0].Buckets) != 1 {
		t.Fatalf("unexpected groups: %+v", out.Groups)
	}
	bucket := out.Groups[0].Buckets[0]
	if bucket.Window != windowMonthly {
		t.Fatalf("window = %q, want %q", bucket.Window, windowMonthly)
	}
	if bucket.ResetTime != "2026-12-27T07:28:23Z" {
		t.Fatalf("reset = %q", bucket.ResetTime)
	}
	if bucket.Description != "已用 1474 / 9000 · 可用重置卡 0 张" {
		t.Fatalf("description = %q", bucket.Description)
	}
	if len(out.Summary) != 0 {
		t.Fatalf("summary = %+v, want empty", out.Summary)
	}
}

func TestQuotaResetUsesAvailableCard(t *testing.T) {
	balance := []byte(`{"code":0,"data":{"available_count":1,"available_count_by_card_key":{"pc_quota_reset_card":1,"quota_reset_card":0},"has_available_card":true}}`)
	sender := &quotaFakeSender{balance: balance, used: []byte(`{"code":0,"msg":"ok"}`)}
	out, err := quotaReset(pluginapi.QuotaResetRequest{StorageJSON: testCredentialJSON(t)}, sender)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Success {
		t.Fatalf("reset not reported as success: %+v", out)
	}
	var body map[string]any
	if json.Unmarshal(sender.lastUse, &body) != nil || body["card_key"] != pcResetCardKey || body["use_request_id"] == "" {
		t.Fatalf("unexpected use payload: %s", sender.lastUse)
	}
	if _, ok := body["card_id"]; ok {
		t.Fatalf("empty card_id must be omitted: %s", sender.lastUse)
	}
	if _, ok := body["trigger_scene"]; ok {
		t.Fatalf("empty trigger_scene must be omitted: %s", sender.lastUse)
	}
}

func TestQuotaResetWithoutCard(t *testing.T) {
	balance := []byte(`{"code":0,"data":{"available_count":0,"available_count_by_card_key":{},"has_available_card":false}}`)
	sender := &quotaFakeSender{balance: balance}
	if _, err := quotaReset(pluginapi.QuotaResetRequest{StorageJSON: testCredentialJSON(t)}, sender); err == nil {
		t.Fatal("expected reset without card to fail")
	}
}
