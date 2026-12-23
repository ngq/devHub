package qualitylint

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ngq/admin-platform/internal/model"
)

// Warning 表示确定性静态质检检出的澄清条目写法告警（对应 spec-clarify check --strict --prd）。
type Warning struct {
	Code    string `json:"code"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

var (
	reTrailingCodeNote = regexp.MustCompile(`[（(]\s*(?:参考代码|源码|代码|source)[^）)]*[）)]`)
	reInlineCodeRef    = regexp.MustCompile("`[A-Za-z0-9_./-]+\\.[A-Za-z0-9]+:\\d+(?:[-–]\\d+)?`")
	reInlineNumbered   = regexp.MustCompile(`(?:^|[^\d])(?:1[)）]|①|\(1\))\s*\S+.*?(?:2[)）]|②|\(2\))\s*\S+`)
	reRawHTTPStatus    = regexp.MustCompile(`(?i)(?:HTTP\s*|状态码\s*|返回\s*)(?:400|401|403|404|409|422|500|502|503)\b`)
	reQuestionBullet   = regexp.MustCompile(`^\s*(?:\d+[\.\)、）]|[-*])\s+\S+`)
	reDenseLineRefs    = regexp.MustCompile(`:\d+(?:[-–]\d+)?(?:[、,，]\s*\d+(?:[-–]\d+)?){5,}`)
)

var jargonReplacements = []struct {
	Term        string
	Replacement string
}{
	{"现网", "现有系统"},
	{"契约", "规则"},
	{"强约束", "强制限制"},
	{"硬编码", "系统写死"},
	{"兜底", "默认处理"},
	{"幂等", "重复提交处理"},
	{"回刷", "补更新历史数据"},
	{"切流", "切换新旧流程"},
	{"白名单", "具体允许的字段/项目清单"},
	{"过滤语义", "筛选显示规则"},
	{"交集语义", "同时满足时的显示规则"},
	{"投影视图", "两处同步展示"},
	{"钳位", "按上限/当月最后一天处理"},
	{"落库", "保存"},
	{"收口", "统一为"},
	{"拉齐", "统一规则"},
	{"互搏", "冲突/矛盾"},
}

// LintEntry 对单条澄清条目执行确定性静态质检，输出可机读的 Warning 列表。
func LintEntry(e model.Entry) []Warning {
	target := strings.TrimSpace(e.Code)
	if target == "" {
		target = e.ID
	}
	title := strings.TrimSpace(e.Title)
	body := strings.TrimSpace(e.BodyMD)
	groupKey := strings.TrimSpace(e.GroupKey)

	var out []Warning
	add := func(code, msg string) {
		out = append(out, Warning{Code: code, Target: target, Message: msg})
	}

	// 1. 标题长度与打包检测（原则上 <=24 字，>36 字必报）
	titleRunes := utf8.RuneCountInString(title)
	if titleRunes > 36 {
		add("OVERLONG_ITEM_TITLE", fmt.Sprintf("条目标题过长（%d 字，建议 ≤24 字、不超过 36 字），请精简或拆分为单决策条目", titleRunes))
	} else if titleRunes > 24 && (strings.Count(title, "、")+strings.Count(title, "与")+strings.Count(title, "及") >= 2) {
		add("OVERLONG_ITEM_TITLE", fmt.Sprintf("条目标题疑似串联多个主题（%d 字且含多个并列词），请确认是否违反「一条一决策」", titleRunes))
	}

	// 2. 分组名检测（推荐 2-6 字短中文模块名；中文需求禁止用英文 group_key）
	if groupKey == "" || strings.EqualFold(groupKey, "general") {
		add("DEFAULT_GROUP_KEY", "group_key 为空或默认 general，请从当前需求章节与项目模块动态提炼 2-6 字中文业务模块名")
	} else {
		if utf8.RuneCountInString(groupKey) > 12 {
			add("OVERLONG_GROUP_TITLE", fmt.Sprintf("分组名 %q 过长（建议 2-6 字、不超过 8 字，不用顿号拼多主题）", groupKey))
		}
		if hasCJK(title+body) && !hasCJK(groupKey) {
			add("ENGLISH_GROUP_KEY", fmt.Sprintf("中文需求中 group_key %q 使用了纯英文，请改为从当前项目需求/源码提炼的 2-6 字中文业务模块名", groupKey))
		}
	}

	// 3. 双转义换行检测
	if strings.Contains(body, `\n`) {
		add("ESCAPED_NEWLINE", "正文包含字面 \\n 双转义换行，请传入真实换行符以保证 Markdown 正常渲染")
	}

	// 4. 数学集合符号检测
	if strings.ContainsAny(title+body, "∪∩") {
		add("MATH_SET_SYMBOL", "检测到数学集合符号 ∪/∩，请改为直白业务语言（如「合并包含」/「同时满足」）")
	}

	// 5. 三段式结构检测（现状 / 影响 / 待确认）
	if body != "" {
		missingParts := make([]string, 0, 3)
		if !strings.Contains(body, "现状") {
			missingParts = append(missingParts, "现状")
		}
		if !strings.Contains(body, "影响") {
			missingParts = append(missingParts, "影响")
		}
		if !strings.Contains(body, "待确认") {
			missingParts = append(missingParts, "待确认")
		}
		if len(missingParts) > 0 {
			add("MISSING_THREE_PART", fmt.Sprintf("正文缺少标准三段式结构：%s", strings.Join(missingParts, "、")))
		}
	}

	// 6. 正文主句嵌入源码锚点检测（允许在「（参考代码：...）」末尾括注中出现）
	strippedNotes := reTrailingCodeNote.ReplaceAllString(body, "")
	if m := reInlineCodeRef.FindString(strippedNotes); m != "" {
		add("INLINE_SOURCE_REF", fmt.Sprintf("源码锚点 %s 夹在中文主句中，请统一放到「现状」末尾括注，如（参考代码：%s）", m, m))
	}

	// 7. 行内顺序编号未拆为有序列表（忽略「建议」/「方案」行）
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.Contains(trimmed, "建议") || strings.Contains(trimmed, "方案") {
			continue
		}
		if reInlineNumbered.MatchString(trimmed) {
			add("INLINE_NUMBERED_LIST", "正文中多条顺序编号（如 1) ... 2) ...）挤在同一行，请拆写为独立导语行 + 空行 + 标准 Markdown 有序列表（1. / 2.）")
			break
		}
	}

	// 8. 待确认子问题过多检测（>=3 个独立问句）
	if qCount := countPendingQuestions(body); qCount >= 3 {
		add("TOO_MANY_QUESTIONS", fmt.Sprintf("「待确认」包含 %d 个独立问句（建议 1-2 问，严禁 ≥3 问），请按「一条一决策」拆条", qCount))
	}

	// 9. 单处堆砌过多离散行号检测
	if reDenseLineRefs.MatchString(body) {
		add("DENSE_LINE_REFS", "单处连续列举 ≥6 个离散行号，请精选 1-3 处最核心行号并写「等处」")
	}

	// 10. 研发黑话与底层 HTTP 状态码检测（排除末尾代码括注与反引号代码块）
	proseOnly := stripCodeSpans(strippedNotes)
	foundJargon := make([]string, 0, 4)
	for _, jr := range jargonReplacements {
		if strings.Contains(title, jr.Term) || strings.Contains(proseOnly, jr.Term) {
			foundJargon = append(foundJargon, fmt.Sprintf("%s→%s", jr.Term, jr.Replacement))
		}
	}
	if m := reRawHTTPStatus.FindString(proseOnly); m != "" {
		foundJargon = append(foundJargon, fmt.Sprintf("%s→改为用户可见提示/结果", strings.TrimSpace(m)))
	}
	if len(foundJargon) > 0 {
		add("PRD_JARGON", fmt.Sprintf("面向产品的业务澄清中含研发黑话/底层状态码（%s），请替换为直白业务表述", strings.Join(foundJargon, "；")))
	}

	return out
}

func countPendingQuestions(body string) int {
	idx := strings.Index(body, "待确认")
	if idx < 0 {
		return 0
	}
	tail := body[idx:]
	lines := strings.Split(tail, "\n")
	count := 0
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "##") || (strings.HasPrefix(trimmed, "**") && !strings.Contains(trimmed, "？") && !strings.Contains(trimmed, "?")) {
			break
		}
		if reQuestionBullet.MatchString(trimmed) && (strings.Contains(trimmed, "？") || strings.Contains(trimmed, "?")) {
			count++
		}
	}
	return count
}

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func stripCodeSpans(s string) string {
	var b strings.Builder
	inCode := false
	for _, r := range s {
		if r == '`' {
			inCode = !inCode
			continue
		}
		if !inCode {
			b.WriteRune(r)
		}
	}
	return b.String()
}
