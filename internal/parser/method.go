package parser

import (
	"sort"
	"strings"

	"codemate-review/internal/model"
)

// MethodExtractor 将 diff hunks 映射到具体的方法变更
type MethodExtractor struct {
	javaParser *JavaCodeParser
}

// NewMethodExtractor 创建 MethodExtractor
func NewMethodExtractor() *MethodExtractor {
	return &MethodExtractor{
		javaParser: NewJavaCodeParser(),
	}
}

// Extract 将 DiffHunk 切片和文件内容映射为 ChangedMethod 切片
//
// 对每个 hunk:
//   - 查找对应文件的内容
//   - 解析文件中的方法
//   - 定位与 hunk 行号区间重叠的方法
//   - 分类为 ADDED（全新增）或 MODIFIED（混合变更）
//   - 填充 FullCode、DiffCode、Callees 等字段
func (e *MethodExtractor) Extract(hunks []DiffHunk, fileContents map[string]string) []model.ChangedMethod {
	// 按文件路径分组 hunk
	hunksByFile := groupHunksByFile(hunks)

	var result []model.ChangedMethod

	for filePath, fileHunks := range hunksByFile {
		content, ok := fileContents[filePath]
		if !ok {
			// 文件内容不存在时，仍然用 hunk 信息生成变更记录
			for _, h := range fileHunks {
				result = append(result, e.buildHunkOnlyChangedMethod(h))
			}
			continue
		}

		// 解析文件中的方法
		var methods []MethodInfo
		if HasJavaExtension(filePath) {
			methods = e.javaParser.Parse(filePath, content)
		}
		// TODO: 后续可扩展对其他语言的解析器

		// 将每个 hunk 映射到方法
		for _, hunk := range fileHunks {
			overlapping := findOverlappingMethods(hunk, methods)
			if len(overlapping) == 0 {
				// hunk 未命中任何方法 → 生成文件级别的变更记录
				result = append(result, e.buildHunkOnlyChangedMethod(hunk))
			} else {
				for _, m := range overlapping {
					result = append(result, e.buildChangedMethod(hunk, m, content))
				}
			}
		}
	}

	return result
}

// classifyChangeType 根据 hunk 中的行变更情况判断变更类型
func classifyChangeType(hunk DiffHunk) model.ChangeType {
	if hunk.RemovedLines == 0 && hunk.AddedLines > 0 {
		return model.ChangeTypeAdded
	}
	return model.ChangeTypeModified
}

// findOverlappingMethods 查找与 hunk 行号区间重叠的方法
//
// 重叠判定：方法区间 [startLine, endLine] 与 hunk 区间 [newStartLine, newStartLine+newLineCount) 有交集。
// 由于 hunk 的 newStartLine 是新文件中的起始行号，而 method 的 startLine/endLine 也是新文件中的行号。
func findOverlappingMethods(hunk DiffHunk, methods []MethodInfo) []MethodInfo {
	if len(methods) == 0 {
		return nil
	}

	hunkEnd := hunk.NewStartLine + hunk.NewLineCount - 1
	var matched []MethodInfo

	for _, m := range methods {
		// 方法区间与 hunk 区间是否有交集
		if m.StartLine <= hunkEnd && m.EndLine >= hunk.NewStartLine {
			matched = append(matched, m)
		}
	}

	// 按起始行号排序，保证输出稳定
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].StartLine < matched[j].StartLine
	})

	return matched
}

// buildChangedMethod 从 hunk 和 MethodInfo 构建 ChangedMethod
func (e *MethodExtractor) buildChangedMethod(hunk DiffHunk, method MethodInfo, fullFileContent string) model.ChangedMethod {
	return model.ChangedMethod{
		FilePath:   hunk.FilePath,
		TypeName:   method.TypeName,
		MethodName: method.MethodName,
		FullCode:   method.FullCode,
		DiffCode:   hunk.HunkContent,
		ChangeType: classifyChangeType(hunk),
		Callees:    method.Callees,
		StartLine:  method.StartLine,
		EndLine:    method.EndLine,
	}
}

// buildHunkOnlyChangedMethod 当 hunk 未命中任何方法时，生成仅包含文件/hunk 信息的变更记录
func (e *MethodExtractor) buildHunkOnlyChangedMethod(hunk DiffHunk) model.ChangedMethod {
	return model.ChangedMethod{
		FilePath:   hunk.FilePath,
		TypeName:   extractTypeNameFromPath(hunk.FilePath),
		MethodName: extractMethodNameFromHunk(hunk.HunkContent),
		FullCode:   "",
		DiffCode:   hunk.HunkContent,
		ChangeType: classifyChangeType(hunk),
		StartLine:  hunk.NewStartLine,
		EndLine:    hunk.NewStartLine + hunk.NewLineCount - 1,
	}
}

// groupHunksByFile 按文件路径对 hunk 分组，保持文件内部顺序
func groupHunksByFile(hunks []DiffHunk) map[string][]DiffHunk {
	groups := make(map[string][]DiffHunk)
	for _, h := range hunks {
		groups[h.FilePath] = append(groups[h.FilePath], h)
	}
	return groups
}

// extractTypeNameFromPath 从文件路径猜测类型名（去掉路径和扩展名）
func extractTypeNameFromPath(filePath string) string {
	// 取最后一段
	parts := strings.Split(filePath, "/")
	last := parts[len(parts)-1]
	// 去掉扩展名
	if idx := strings.LastIndex(last, "."); idx >= 0 {
		last = last[:idx]
	}
	return last
}

// extractMethodNameFromHunk 从 hunk 内容中尝试提取方法名（保守启发式）
func extractMethodNameFromHunk(hunkContent string) string {
	lines := strings.Split(hunkContent, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// 去掉 +/- 前缀
		code := strings.TrimPrefix(trimmed, "+")
		code = strings.TrimPrefix(code, "-")
		code = strings.TrimSpace(code)

		// 匹配类似 "public void foo(...)" 或 "func foo(...)" 的模式
		if m := reMethodDecl.FindStringSubmatch(code); m != nil {
			return m[2]
		}

		// Go 函数
		if strings.HasPrefix(code, "func ") {
			// func foo(...)
			afterFunc := strings.TrimPrefix(code, "func ")
			if idx := strings.Index(afterFunc, "("); idx > 0 {
				// 处理 receiver: func (r *T) Foo(...)
				if strings.HasPrefix(afterFunc, "(") {
					if parenIdx := strings.Index(afterFunc, ")"); parenIdx > 0 {
						afterParen := strings.TrimSpace(afterFunc[parenIdx+1:])
						if spaceIdx := strings.Index(afterParen, "("); spaceIdx > 0 {
							return afterParen[:spaceIdx]
						}
					}
				}
				return afterFunc[:idx]
			}
		}
	}
	return ""
}
