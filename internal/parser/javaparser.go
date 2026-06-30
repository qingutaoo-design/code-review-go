package parser

import (
	"regexp"
	"strings"
	"unicode"
)

// MethodInfo 解析出的 Java 方法信息
type MethodInfo struct {
	TypeName   string   // 所属类型名
	MethodName string   // 方法名
	StartLine  int      // 起始行号（1-based）
	EndLine    int      // 结束行号（1-based）
	FullCode   string   // 方法的完整代码
	Callees    []string // 方法内部调用的其他方法名
}

// reMethodDecl 匹配 Java 方法声明行 —— 支持常见修饰符组合
//
// 匹配形式:
//
//	[public|protected|private] [static] [final] [abstract] [synchronized]
//	[<T>] returnType methodName(...) [throws ...] {
//
// 也匹配构造方法（类型名作方法名）和接口默认方法。
var reMethodDecl = regexp.MustCompile(
	`^\s*(?:(?:public|protected|private|static|final|abstract|synchronized|native|strictfp)\s+)*` +
		`(?:<[^>]+>\s+)?` +
		`([A-Za-z_]\w*(?:\.\w+)?(?:\[\])?|void)\s+` +
		`([A-Za-z_]\w*)\s*\(` +
		`[^)]*\)\s*` +
		`(?:\s*throws\s+[\w.,\s]+)?` +
		`\s*(\{|;)`,
)

// reAnnotation 判断是否为 Java 注解行
var reAnnotation = regexp.MustCompile(`^\s*@\w+`)

// reTypeName 匹配类/接口/enum 声明
var reTypeName = regexp.MustCompile(
	`^\s*(?:public\s+)?(?:abstract\s+|final\s+)?` +
		`(?:class|interface|@interface|enum|record)\s+` +
		`([A-Za-z_]\w*)`,
)

// reMethodCall 匹配简单的方法调用（非关键字，非本行声明）
var reMethodCall = regexp.MustCompile(`([a-z_]\w*)\s*\(`)

// JavaCodeParser 解析 Java 源码提取方法声明
type JavaCodeParser struct{}

// NewJavaCodeParser 创建 JavaCodeParser
func NewJavaCodeParser() *JavaCodeParser {
	return &JavaCodeParser{}
}

// Parse 解析 Java 源码，返回所有方法信息
func (p *JavaCodeParser) Parse(filePath string, content string) []MethodInfo {
	lines := strings.Split(content, "\n")
	return p.parseLines(filePath, lines)
}

func (p *JavaCodeParser) parseLines(filePath string, lines []string) []MethodInfo {
	var methods []MethodInfo
	currentTypeName := extractTypeName(lines)

	braceDepth := 0
	methodStart := -1
	methodName := ""
	inMethod := false

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		// 跳过空行、注解、包/导入、注释
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*") ||
			strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "/**") ||
			strings.HasPrefix(trimmed, "@") || strings.HasPrefix(trimmed, "import ") ||
			strings.HasPrefix(trimmed, "package ") {
			continue
		}

		// 不在方法体内时，检查是否是方法声明
		if !inMethod {
			if m := reMethodDecl.FindStringSubmatch(line); m != nil {
				methodName = m[2]
				methodStart = i

				// 如果方法以 ; 结尾（抽象方法或接口方法），不进入 brace 追踪
				if strings.HasSuffix(strings.TrimSpace(line), ";") {
					callees := extractCallees(lines[i:min(i+1, len(lines))])
					methods = append(methods, MethodInfo{
						TypeName:   currentTypeName,
						MethodName: methodName,
						StartLine:  i + 1, // 1-based
						EndLine:    i + 1,
						FullCode:   line,
						Callees:    callees,
					})
					methodName = ""
					methodStart = -1
				} else {
					inMethod = true
					braceDepth = 0
					// 统计本行中的括号
					braceDepth += strings.Count(line, "{")
					braceDepth -= strings.Count(line, "}")
				}
			}
			continue
		}

		// 在方法体内，统计括号深度
		braceDepth += strings.Count(line, "{")
		braceDepth -= strings.Count(line, "}")

		if braceDepth <= 0 {
			// 方法结束
			inMethod = false

			// 提取方法完整代码
			fullCodeLines := lines[methodStart : i+1]
			fullCode := strings.Join(fullCodeLines, "\n")

			callees := extractCallees(fullCodeLines)

			methods = append(methods, MethodInfo{
				TypeName:   currentTypeName,
				MethodName: methodName,
				StartLine:  methodStart + 1, // 1-based
				EndLine:    i + 1,
				FullCode:   fullCode,
				Callees:    callees,
			})

			methodName = ""
			methodStart = -1
		}
	}

	return methods
}

// extractTypeName 从行中提取类型名
func extractTypeName(lines []string) string {
	for _, line := range lines {
		if m := reTypeName.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

// extractCallees 从代码行中提取被调用的方法名
func extractCallees(lines []string) []string {
	seen := make(map[string]bool)
	var callees []string

	// 收集本段代码中所有的方法声明名（用于排除自身）
	declaredMethods := make(map[string]bool)
	for _, line := range lines {
		if m := reMethodDecl.FindStringSubmatch(line); m != nil {
			declaredMethods[m[2]] = true
		}
	}

	for _, line := range lines {
		matches := reMethodCall.FindAllStringSubmatch(line, -1)
		for _, m := range matches {
			name := m[1]
			// 过滤关键字和常见的非调用词
			if isKeyword(name) || declaredMethods[name] {
				continue
			}
			if !seen[name] {
				seen[name] = true
				callees = append(callees, name)
			}
		}
	}
	return callees
}

// isKeyword 判断是否为 Java 关键字/保留字（排除方法调用误匹配）
func isKeyword(s string) bool {
	switch s {
	case "if", "else", "for", "while", "do", "switch", "case", "return",
		"catch", "try", "finally", "throw", "throws", "new", "this", "super",
		"assert", "break", "continue", "default", "instanceof", "synchronized",
		"var", "yield", "record", "sealed", "permits":
		return true
	}
	return false
}

// HasJavaExtension 判断文件是否为 Java 源文件
func HasJavaExtension(filePath string) bool {
	return strings.HasSuffix(filePath, ".java")
}

// isWhitespaceOrComment 判断行是否为空白、注释或注解
func isWhitespaceOrComment(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "" ||
		strings.HasPrefix(trimmed, "//") ||
		strings.HasPrefix(trimmed, "/*") ||
		strings.HasPrefix(trimmed, "*") ||
		reAnnotation.MatchString(trimmed)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// isLetterOrDigit 用于标识符边界判断
func isLetterOrDigit(ch rune) bool {
	return unicode.IsLetter(ch) || unicode.IsDigit(ch) || ch == '_'
}
