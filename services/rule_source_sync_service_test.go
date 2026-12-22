package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ablate-ai/RuleFlow/database"
)

type fakeRuleSourceStore struct {
	source  database.RuleSource
	results int
	errors  []string
}

func (f *fakeRuleSourceStore) GetByID(context.Context, int64) (*database.RuleSource, error) {
	s := f.source
	return &s, nil
}

func (f *fakeRuleSourceStore) GetByName(context.Context, string) (*database.RuleSource, error) {
	s := f.source
	return &s, nil
}

func (f *fakeRuleSourceStore) List(context.Context) ([]database.RuleSource, error) {
	return []database.RuleSource{f.source}, nil
}

func (f *fakeRuleSourceStore) UpdateSyncResult(_ context.Context, _ int64, raw string, parsed json.RawMessage, count int, syncErr error) error {
	f.results++
	f.source.RawContent, f.source.ParsedRules, f.source.RuleCount = raw, parsed, count
	f.source.LastSyncError = nil
	if syncErr != nil {
		msg := syncErr.Error()
		f.source.LastSyncError = &msg
	}
	return nil
}

func (f *fakeRuleSourceStore) UpdateSyncError(_ context.Context, _ int64, syncErr error) error {
	msg := syncErr.Error()
	f.errors = append(f.errors, msg)
	f.source.LastSyncError = &msg
	return nil
}

func remoteSource(previousRules int) database.RuleSource {
	lines := make([]string, previousRules)
	for i := range lines {
		lines[i] = "DOMAIN-SUFFIX,old" + string(rune('a'+i%26)) + strings.Repeat("x", i/26) + ".example"
	}
	raw := strings.Join(lines, "\n")
	parsed, count, _ := database.ParseRuleSourceContent(raw, "surge")
	return database.RuleSource{ID: 1, Name: "cn", URL: "https://upstream.example/cn.conf", SourceFormat: "surge",
		Enabled: true, AutoRefresh: true, RefreshInterval: 43200, RawContent: raw, ParsedRules: parsed, RuleCount: count}
}

func manyRules(n int) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = "DOMAIN-SUFFIX,new" + string(rune('a'+i%26)) + strings.Repeat("y", i/26) + ".example"
	}
	return strings.Join(lines, "\n")
}

// 上游出错、返回无法解析的内容或规则骤减时，已同步的规则必须原样保留，只记录错误。
func TestRemoteSyncKeepsPreviousRulesOnFailure(t *testing.T) {
	cases := []struct {
		name    string
		fetch   func(context.Context, string) (string, error)
		manual  bool
		wantErr string
	}{
		{"拉取失败", func(context.Context, string) (string, error) { return "", errors.New("timeout") }, false, "拉取规则源失败"},
		{"返回网页", func(context.Context, string) (string, error) { return "<html>502 Bad Gateway</html>", nil }, false, "没有解析出任何规则"},
		{"自动同步骤减", func(context.Context, string) (string, error) { return manyRules(40), nil }, false, "骤减"},
		{"手动同步也不接受 0 条", func(context.Context, string) (string, error) { return "", nil }, true, "没有解析出任何规则"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeRuleSourceStore{source: remoteSource(100)}
			before := store.source
			svc := newRuleSourceSyncService(store)
			svc.fetch = tc.fetch

			_, err := svc.syncRuleSource(context.Background(), 1, tc.manual)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), "已保留上一份 100 条规则") {
				t.Fatalf("错误不对: %v", err)
			}
			if store.results != 0 || store.source.RuleCount != 100 || store.source.RawContent != before.RawContent ||
				string(store.source.ParsedRules) != string(before.ParsedRules) {
				t.Fatalf("规则被改动了: results=%d count=%d", store.results, store.source.RuleCount)
			}
			if len(store.errors) != 1 || store.source.LastSyncError == nil {
				t.Fatalf("应记录一次同步错误: %v", store.errors)
			}
		})
	}
}

func TestRemoteSyncAcceptsShrinkWhenManual(t *testing.T) {
	store := &fakeRuleSourceStore{source: remoteSource(100)}
	svc := newRuleSourceSyncService(store)
	svc.fetch = func(context.Context, string) (string, error) { return manyRules(40), nil }

	count, err := svc.syncRuleSource(context.Background(), 1, true)
	if err != nil || count != 40 || store.source.RuleCount != 40 || store.source.LastSyncError != nil {
		t.Fatalf("手动同步应接受骤减: count=%d err=%v", count, err)
	}
}

func TestRemoteSyncAcceptsNormalUpdate(t *testing.T) {
	store := &fakeRuleSourceStore{source: remoteSource(100)}
	failed := "拉取规则源失败: timeout"
	store.source.LastSyncError = &failed
	svc := newRuleSourceSyncService(store)
	svc.fetch = func(context.Context, string) (string, error) { return manyRules(90), nil }

	count, err := svc.syncRuleSource(context.Background(), 1, false)
	if err != nil || count != 90 || store.source.LastSyncError != nil {
		t.Fatalf("正常更新应成功并清除错误: count=%d err=%v", count, err)
	}
}

func TestNextSyncWaitRetriesSoonerAfterFailure(t *testing.T) {
	src := database.RuleSource{RefreshInterval: 43200}
	if got := nextSyncWait(src); got != 12*time.Hour {
		t.Fatalf("正常应按刷新周期: %v", got)
	}
	msg := "boom"
	src.LastSyncError = &msg
	if got := nextSyncWait(src); got != syncFailureRetry {
		t.Fatalf("失败后应 %v 后重试: %v", syncFailureRetry, got)
	}
	src.RefreshInterval = 60
	if got := nextSyncWait(src); got != time.Minute {
		t.Fatalf("刷新周期更短时按刷新周期: %v", got)
	}
}
