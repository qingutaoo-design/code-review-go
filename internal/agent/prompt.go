package agent

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// PromptTemplates 提示词模板加载与渲染
type PromptTemplates struct {
	mu       sync.RWMutex
	templates map[string]string // key: templateName, value: raw template content
	baseDir  string             // 提示词文件目录
}

// NewPromptTemplates 创建模板管理器
func NewPromptTemplates(baseDir string) *PromptTemplates {
	return &PromptTemplates{
		templates: make(map[string]string),
		baseDir:   baseDir,
	}
}

// Load 加载指定名称的提示词模板文件（.md 扩展名自动补全）
func (p *PromptTemplates) Load(name string) (string, error) {
	p.mu.RLock()
	if content, ok := p.templates[name]; ok {
		p.mu.RUnlock()
		return content, nil
	}
	p.mu.RUnlock()

	// 尝试加载文件
	filename := name
	if !strings.HasSuffix(filename, ".md") {
		filename += ".md"
	}
	filePath := filepath.Join(p.baseDir, filename)

	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("load prompt template %q: %w", name, err)
	}

	content := string(data)

	p.mu.Lock()
	p.templates[name] = content
	p.mu.Unlock()

	return content, nil
}

// Render 渲染模板，替换 ${var} 占位符
// 支持的变量：
//
//	filePath, typeName, methodName, fullCode, diffCode,
//	projectBuildTool, projectFrameworks, customRules,
//	outputFormat, projectReferences
func (p *PromptTemplates) Render(template string, vars PromptVars) (string, error) {
	result := template

	replacements := map[string]string{
		"filePath":           vars.FilePath,
		"typeName":           vars.TypeName,
		"methodName":         vars.MethodName,
		"fullCode":           vars.FullCode,
		"diffCode":           vars.DiffCode,
		"projectBuildTool":   vars.ProjectBuildTool,
		"projectFrameworks":  vars.ProjectFrameworks,
		"customRules":        vars.CustomRules,
		"outputFormat":       vars.OutputFormat,
		"projectReferences":  vars.ProjectReferences,
	}

	for key, value := range replacements {
		placeholder := "${" + key + "}"
		result = strings.ReplaceAll(result, placeholder, value)
	}

	// 检查是否还有未替换的占位符
	if remaining := findUnresolved(result); len(remaining) > 0 {
		return result, fmt.Errorf("unresolved template variables: %v", remaining)
	}

	return result, nil
}

// LoadAndRender 一步完成加载和渲染
func (p *PromptTemplates) LoadAndRender(name string, vars PromptVars) (string, error) {
	template, err := p.Load(name)
	if err != nil {
		return "", err
	}
	return p.Render(template, vars)
}

// CacheSize 返回缓存中的模板数量
func (p *PromptTemplates) CacheSize() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.templates)
}

// ClearCache 清空模板缓存
func (p *PromptTemplates) ClearCache() {
	p.mu.Lock()
	p.templates = make(map[string]string)
	p.mu.Unlock()
}

// PromptVars 模板渲染变量
type PromptVars struct {
	FilePath          string
	TypeName          string
	MethodName        string
	FullCode          string
	DiffCode          string
	ProjectBuildTool  string
	ProjectFrameworks string
	CustomRules       string
	OutputFormat      string
	ProjectReferences string
}

// PromptVarsFromContext 从 ChangedMethod 和上下文构建变量
func PromptVarsFromContext(method ChangedMethod, outputFormat string, customRules string, projectReferences string) PromptVars {
	vars := PromptVars{
		FilePath:     method.FilePath,
		TypeName:     method.TypeName,
		MethodName:   method.MethodName,
		FullCode:     method.FullCode,
		DiffCode:     method.DiffCode,
		OutputFormat: outputFormat,
		CustomRules:  customRules,
	}
	if projectReferences != "" {
		vars.ProjectReferences = projectReferences
	}
	return vars
}

// SetProjectInfo 设置项目信息到变量
func (v *PromptVars) SetProjectInfo(buildTool string, frameworks []string) {
	v.ProjectBuildTool = buildTool
	if len(frameworks) > 0 {
		var buf bytes.Buffer
		for i, f := range frameworks {
			if i > 0 {
				buf.WriteString(", ")
			}
			buf.WriteString(f)
		}
		v.ProjectFrameworks = buf.String()
	}
}

// DefaultOutputFormat 默认 JSON 输出格式说明
const DefaultOutputFormat = `{
  "items": [
    {
      "line": <行号>,
      "title": "<问题标题>",
      "description": "<问题描述>",
      "suggestion": "<修复建议>",
      "suggestedCode": "<建议代码>",
      "severity": "<critical|high|medium|low>",
      "confidence": <0-100>,
      "references": ["参考链接或文件"]
    }
  ]
}`

// findUnresolved 找出未替换的 ${...} 占位符
func findUnresolved(s string) []string {
	var unresolved []string
	start := 0
	for {
		begin := strings.Index(s[start:], "${")
		if begin < 0 {
			break
		}
		begin += start
		end := strings.Index(s[begin:], "}")
		if end < 0 {
			break
		}
		end += begin
		placeholder := s[begin : end+1]
		unresolved = append(unresolved, placeholder)
		start = end + 1
	}
	return unresolved
}
