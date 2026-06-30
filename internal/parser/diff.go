package parser

import (
	"regexp"
	"strconv"
	"strings"
)

// DiffHunk 表示一个 diff hunk 单元
type DiffHunk struct {
	FilePath     string // 文件路径（取自 diff --git 行）
	NewStartLine int    // hunk 在新文件中的起始行号
	NewLineCount int    // hunk 在新文件中的行数
	AddedLines   int    // 本 hunk 中新增的行数
	RemovedLines int    // 本 hunk 中删除的行数
	HunkContent  string // hunk 的完整内容（包括 @@ 行）
}

// reDiffFile 匹配 "diff --git a/xxx b/xxx"
var reDiffFile = regexp.MustCompile(`^diff\s--git\s+a/(\.?\S+)\s+b/(\S+)`)

// reHunkHeader 匹配 "@@ -L,S +L,S @@"
var reHunkHeader = regexp.MustCompile(`^@@\s+-(\d+),?(\d*)\s+\+(\d+),?(\d*)\s+@@`)

// PRDiffParser 解析 Git unified diff 文本
type PRDiffParser struct{}

// NewPRDiffParser 创建 PRDiffParser
func NewPRDiffParser() *PRDiffParser {
	return &PRDiffParser{}
}

// Parse 将原始 diff 文本解析为 DiffHunk 切片
func (p *PRDiffParser) Parse(rawDiff string) []DiffHunk {
	if strings.TrimSpace(rawDiff) == "" {
		return nil
	}

	lines := strings.Split(rawDiff, "\n")
	var hunks []DiffHunk

	var currentFile string
	var currentHunk *DiffHunk
	var hunkLines []string

	flushHunk := func() {
		if currentHunk != nil {
			currentHunk.HunkContent = strings.TrimRight(strings.Join(hunkLines, "\n"), "\n")
			currentHunk.NewLineCount = countNonDeletedLines(hunkLines)
			hunks = append(hunks, *currentHunk)
			currentHunk = nil
			hunkLines = nil
		}
	}

	for _, line := range lines {
		// 检测新文件
		if m := reDiffFile.FindStringSubmatch(line); m != nil {
			flushHunk()
			// m[2] 是 b/ 后的路径，优先用 b/ 侧的路径
			currentFile = m[2]
			continue
		}

		// 检测 hunk 头
		if m := reHunkHeader.FindStringSubmatch(line); m != nil {
			flushHunk()

			newStart := parseInt(m[3])
			newCount := parseInt(m[4])
			if newCount == 0 {
				newCount = 1 // 当只有单行时 Git 有时省略 count
			}

			currentHunk = &DiffHunk{
				FilePath:     currentFile,
				NewStartLine: newStart,
				NewLineCount: newCount,
			}
			hunkLines = append(hunkLines, line)
			continue
		}

		if currentHunk != nil {
			hunkLines = append(hunkLines, line)
			if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
				currentHunk.AddedLines++
			} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
				currentHunk.RemovedLines++
			}
		}
	}

	flushHunk()
	return hunks
}

// countNonDeletedLines 统计 hunk 中非删除行的数量（上下文行 + 新增行 = 新文件中的行数）
func countNonDeletedLines(lines []string) int {
	count := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++") || reHunkHeader.MatchString(line) {
			continue
		}
		if !strings.HasPrefix(line, "-") {
			count++
		}
	}
	return count
}

func parseInt(s string) int {
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}
