package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/ablate-ai/RuleFlow/database"
	"github.com/ablate-ai/RuleFlow/internal/app"
)

// ruleSourceStore 是同步服务用到的规则源存储操作。
type ruleSourceStore interface {
	GetByID(ctx context.Context, id int64) (*database.RuleSource, error)
	GetByName(ctx context.Context, name string) (*database.RuleSource, error)
	List(ctx context.Context) ([]database.RuleSource, error)
	UpdateSyncResult(ctx context.Context, id int64, rawContent string, parsedRules json.RawMessage, ruleCount int, syncErr error) error
	UpdateSyncError(ctx context.Context, id int64, syncErr error) error
}

const (
	// 自动同步时，规则数骤减到不足一半视为上游异常（临时出错、返回了不完整的内容），保留上一份。
	// 规则太少的规则源波动大，不做这项检查。手动同步视为确认，不检查。
	shrinkGuardMinRules = 50
	// 同步失败后不等满刷新周期，过这么久就重试。
	syncFailureRetry = 10 * time.Minute
)

type RuleSourceSyncService struct {
	repo  ruleSourceStore
	fetch func(ctx context.Context, url string) (string, error)
}

func NewRuleSourceSyncService(repo *database.RuleSourceRepo) *RuleSourceSyncService {
	return newRuleSourceSyncService(repo)
}

func newRuleSourceSyncService(repo ruleSourceStore) *RuleSourceSyncService {
	return &RuleSourceSyncService{
		repo: repo,
		fetch: func(ctx context.Context, url string) (string, error) {
			content, _, err := app.FetchSubscriptionContent(ctx, url)
			return content, err
		},
	}
}

// SyncRuleSource 立即同步一个规则源（手动触发）。
func (s *RuleSourceSyncService) SyncRuleSource(ctx context.Context, id int64) (int, error) {
	return s.syncRuleSource(ctx, id, true)
}

func (s *RuleSourceSyncService) syncRuleSource(ctx context.Context, id int64, manual bool) (int, error) {
	source, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return 0, err
	}
	if !source.Enabled {
		return 0, fmt.Errorf("规则源已禁用: %s", source.Name)
	}

	log.Printf("[rule-sync] 开始同步规则源: id=%d name=%s", source.ID, source.Name)

	// 如果 URL 为空，说明是手动维护的规则源
	if source.URL == "" {
		if source.RawContent == "" {
			return 0, fmt.Errorf("手动规则源未配置规则内容")
		}

		log.Printf("[rule-sync] 解析手动规则源内容: id=%d name=%s", source.ID, source.Name)
		parsed, ruleCount, err := database.ParseRuleSourceContent(source.RawContent, source.SourceFormat)
		if err != nil {
			_ = s.repo.UpdateSyncResult(ctx, id, source.RawContent, json.RawMessage("[]"), 0, err)
			return 0, fmt.Errorf("解析规则源失败: %w", err)
		}

		if err := s.repo.UpdateSyncResult(ctx, id, source.RawContent, parsed, ruleCount, nil); err != nil {
			return 0, err
		}

		return ruleCount, nil
	}

	// 远程规则源：任何一步失败都保留上一份规则，只记录错误，避免上游抖动把规则清空。
	content, err := s.fetch(ctx, source.URL)
	if err != nil {
		return 0, s.keepPrevious(ctx, source, fmt.Errorf("拉取规则源失败: %w", err))
	}

	parsed, ruleCount, err := database.ParseRuleSourceContent(content, source.SourceFormat)
	if err != nil {
		return 0, s.keepPrevious(ctx, source, fmt.Errorf("解析规则源失败: %w", err))
	}
	if err := checkRemoteRuleCount(source.RuleCount, ruleCount, manual); err != nil {
		return 0, s.keepPrevious(ctx, source, err)
	}

	if err := s.repo.UpdateSyncResult(ctx, id, content, parsed, ruleCount, nil); err != nil {
		return 0, err
	}

	return ruleCount, nil
}

// checkRemoteRuleCount 判断新拉到的规则能否替换上一份：0 条一律不替换；自动同步时规则数骤减到不足一半也不替换。
func checkRemoteRuleCount(previous, next int, manual bool) error {
	if next == 0 {
		return fmt.Errorf("拉到的内容没有解析出任何规则")
	}
	if !manual && previous >= shrinkGuardMinRules && next*2 < previous {
		return fmt.Errorf("规则数从 %d 骤减到 %d，疑似上游异常；确认无误可手动同步", previous, next)
	}
	return nil
}

// keepPrevious 记录同步错误，保留已有的规则内容。
func (s *RuleSourceSyncService) keepPrevious(ctx context.Context, source *database.RuleSource, syncErr error) error {
	if source.RuleCount > 0 {
		syncErr = fmt.Errorf("%w（已保留上一份 %d 条规则）", syncErr, source.RuleCount)
	}
	if err := s.repo.UpdateSyncError(ctx, source.ID, syncErr); err != nil {
		log.Printf("[rule-sync] 记录同步错误失败: id=%d err=%v", source.ID, err)
	}
	return syncErr
}

func (s *RuleSourceSyncService) loadSourceRules(ctx context.Context, name string) ([]app.RuleSetRule, error) {
	source, err := s.repo.GetByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if len(source.ParsedRules) == 0 {
		return nil, fmt.Errorf("规则源尚未同步: %s", source.Name)
	}
	var rules []app.RuleSetRule
	if err := json.Unmarshal(source.ParsedRules, &rules); err != nil {
		return nil, fmt.Errorf("读取已同步规则失败: %w", err)
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("规则源没有可导出的规则: %s", source.Name)
	}
	return rules, nil
}

func (s *RuleSourceSyncService) ExportRuleSource(ctx context.Context, name string, target string) (string, error) {
	rules, err := s.loadSourceRules(ctx, name)
	if err != nil {
		return "", err
	}
	return app.ExportRuleSet(rules, target)
}

// ExportRuleSourceSRS 将规则源编译为 sing-box SRS 二进制格式写入 w
func (s *RuleSourceSyncService) ExportRuleSourceSRS(ctx context.Context, name string, w io.Writer) error {
	rules, err := s.loadSourceRules(ctx, name)
	if err != nil {
		return err
	}
	return app.WriteSRS(rules, w)
}

func (s *RuleSourceSyncService) SyncDueSources(ctx context.Context) {
	sources, err := s.repo.List(ctx)
	if err != nil {
		log.Printf("[rule-sync] 获取规则源列表失败: %v", err)
		return
	}

	now := time.Now()
	for _, source := range sources {
		if !source.Enabled || !source.AutoRefresh {
			continue
		}
		if source.LastSyncedAt != nil && now.Sub(*source.LastSyncedAt) < nextSyncWait(source) {
			continue
		}
		syncCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		if _, err := s.syncRuleSource(syncCtx, source.ID, false); err != nil {
			log.Printf("[rule-sync] 同步规则源失败: id=%d err=%v", source.ID, err)
		}
		cancel()
	}
}

// nextSyncWait 返回距上次同步多久后再同步：正常按刷新周期，上次失败时最多等 syncFailureRetry。
func nextSyncWait(source database.RuleSource) time.Duration {
	wait := time.Duration(source.RefreshInterval) * time.Second
	if source.LastSyncError != nil && wait > syncFailureRetry {
		wait = syncFailureRetry
	}
	return wait
}
