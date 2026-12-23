package qualitylint

import (
	"testing"

	"github.com/ngq/admin-platform/internal/model"
)

func TestLintEntry_CleanSpecClarifyStylePassesWithZeroWarnings(t *testing.T) {
	entry := model.Entry{
		Code:     "L1",
		GroupKey: "登录认证",
		Severity: "high",
		Title:    "密码输错锁定后多久自动解锁",
		BodyMD: "**建议**：1) 锁定 30 分钟后自动解锁（推荐，兼顾防爆破与自助恢复）；2) 锁定 24 小时并支持管理员手动解锁\n\n" +
			"**现状**：登录规则 :18 规定“连续输错 5 次锁定账号，次日零点自动解锁”；异常处理表 :45 写“锁定 30 分钟后可重试”。当前系统尚未实现输错锁定（参考代码：`src/auth/login.ts:64`）。\n\n" +
			"**影响**：例如用户在 23:55 触发锁定，按 :18 只需等 5 分钟，按 :45 需等 30 分钟。\n\n" +
			"**待确认**：\n\n" +
			"1. 锁定恢复时长以 30 分钟滚动窗口还是次日零点为准？",
	}
	warns := LintEntry(entry)
	if len(warns) != 0 {
		t.Fatalf("expected 0 warnings for clean entry, got %+v", warns)
	}
}

func TestLintEntry_DetectsBundlingJargonInlineRefAndEscapedNewlines(t *testing.T) {
	bad := model.Entry{
		Code:     "B-01",
		GroupKey: "general",
		Severity: "blocking",
		Title:    "登录锁定逻辑、多级部门筛选语义、导出字段范围与历史数据兼容边界一并确认",
		BodyMD:   `**现状**：1) 现网契约要求 ` + "`src/auth/login.ts:42`" + ` 返回 400 且满足 A ∪ B。2) 请查看 :1、2、3、4、5、6、7。\n**影响**：前后端分歧。\n**待确认**：\n1. 问题一？\n2. 问题二？\n3. 问题三？`,
	}
	warns := LintEntry(bad)
	codes := map[string]bool{}
	for _, w := range warns {
		codes[w.Code] = true
	}
	expected := []string{
		"OVERLONG_ITEM_TITLE",
		"DEFAULT_GROUP_KEY",
		"ESCAPED_NEWLINE",
		"MATH_SET_SYMBOL",
		"INLINE_SOURCE_REF",
		"INLINE_NUMBERED_LIST",
		"DENSE_LINE_REFS",
		"PRD_JARGON",
	}
	for _, code := range expected {
		if !codes[code] {
			t.Errorf("expected warning %s, got %+v", code, warns)
		}
	}

	multiQ := model.Entry{
		Code:     "M1",
		GroupKey: "菜单范围",
		Title:    "三个争议菜单是否纳入本期",
		BodyMD: "**现状**：原文未定。\n\n**影响**：影响排期。\n\n**待确认**：\n\n" +
			"1. 客户端独立入口页是否新建？\n" +
			"2. 是否拆分独立异常管理菜单？\n" +
			"3. 是否新增独立台账导出菜单？",
	}
	qWarns := LintEntry(multiQ)
	foundTooMany := false
	for _, w := range qWarns {
		if w.Code == "TOO_MANY_QUESTIONS" {
			foundTooMany = true
		}
	}
	if !foundTooMany {
		t.Fatalf("expected TOO_MANY_QUESTIONS, got %+v", qWarns)
	}

	engGroup := model.Entry{
		Code:     "O1",
		GroupKey: "billing",
		Title:    "订单取消后是否自动退回已扣余额",
		BodyMD:   "**现状**：原文冲突。\n\n**影响**：资金结果相反。\n\n**待确认**：\n\n1. 取消订单是否全额退回余额？",
	}
	egWarns := LintEntry(engGroup)
	foundEngGroup := false
	for _, w := range egWarns {
		if w.Code == "ENGLISH_GROUP_KEY" {
			foundEngGroup = true
		}
	}
	if !foundEngGroup {
		t.Fatalf("expected ENGLISH_GROUP_KEY for Chinese entry with English group_key, got %+v", egWarns)
	}
}
