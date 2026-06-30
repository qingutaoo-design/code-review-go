package parser

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"codemate-review/internal/model"
)

// ProjectInfoDetector 检测项目构建工具、框架和语言信息
type ProjectInfoDetector struct {
	rootDir string
}

// NewProjectInfoDetector 创建 ProjectInfoDetector
//
//   - rootDir: 项目根目录路径（用于本地检测）。可传空字符串，此时只支持 DetectFromList。
func NewProjectInfoDetector(rootDir string) *ProjectInfoDetector {
	return &ProjectInfoDetector{rootDir: rootDir}
}

// Detect 扫描项目根目录（本地文件系统），识别构建工具、框架、语言及版本，并估算代码行数。
func (d *ProjectInfoDetector) Detect() model.ProjectInfo {
	info := model.ProjectInfo{}

	// 1. 检测构建工具和语言
	d.detectBuildTool(&info)

	// 2. 检测框架
	info.Frameworks = d.detectFrameworks()

	// 3. 估算代码行数
	info.SizeLoc = d.estimateLoc()

	return info
}

// detectBuildTool 根据项目根目录下的配置文件检测构建工具
func (d *ProjectInfoDetector) detectBuildTool(info *model.ProjectInfo) {
	entries := d.listRootEntries()

	for _, name := range entries {
		switch strings.ToLower(name) {
		case "pom.xml":
			info.BuildTool = "maven"
			if info.Language == "" {
				info.Language = "java"
			}
			info.LanguageVer = d.extractJavaVersionFromPom(filepath.Join(d.rootDir, name))

		case "build.gradle", "build.gradle.kts":
			info.BuildTool = "gradle"
			if info.Language == "" {
				info.Language = "java"
			}
			info.LanguageVer = d.extractVersionFromGradle(filepath.Join(d.rootDir, name))

		case "go.mod":
			info.BuildTool = "go"
			info.Language = "go"
			info.LanguageVer = d.extractGoVersion(filepath.Join(d.rootDir, name))

		case "package.json":
			info.BuildTool = "npm"
			if info.Language == "" {
				info.Language = "javascript"
			}
			// 检查是否有 TypeScript 的迹象
			if d.hasTypeScriptFiles() {
				info.Language = "typescript"
			}
			info.LanguageVer = d.extractNodeVersion(filepath.Join(d.rootDir, name))

		case "cargo.toml":
			info.BuildTool = "cargo"
			if info.Language == "" {
				info.Language = "rust"
			}

		case "gemfile":
			info.BuildTool = "bundler"
			if info.Language == "" {
				info.Language = "ruby"
			}

		case "requirements.txt", "setup.py", "setup.cfg", "pyproject.toml":
			if info.BuildTool == "" {
				info.BuildTool = "pip"
			}
			if info.Language == "" {
				info.Language = "python"
			}

		case "composer.json":
			info.BuildTool = "composer"
			if info.Language == "" {
				info.Language = "php"
			}

		case "makefile":
			if info.BuildTool == "" {
				info.BuildTool = "make"
			}
		}

		// 一旦语言确定，不必再检查其他
		if info.Language != "" && info.BuildTool != "" {
			break
		}
	}

	// 如果仍未识别出语言，根据文件扩展名推断
	if info.Language == "" {
		info.Language = d.inferLanguageFromFiles()
	}
	if info.BuildTool == "" {
		info.BuildTool = d.inferBuildToolFromLanguage(info.Language)
	}
}

// detectFrameworks 扫描项目文件内容识别框架
func (d *ProjectInfoDetector) detectFrameworks() []string {
	frameworkSignals := []struct {
		name     string
		patterns []string // 文件名或文件内容模式
		checkFn  func() bool
	}{
		{name: "spring", patterns: []string{"pom.xml", "build.gradle"}},
		{name: "spring-boot", patterns: []string{"pom.xml", "build.gradle"}},
		{name: "mybatis", patterns: []string{"pom.xml", "build.gradle"}},
		{name: "hibernate", patterns: []string{"pom.xml", "build.gradle"}},
		{name: "react", patterns: []string{"package.json"}},
		{name: "vue", patterns: []string{"package.json"}},
		{name: "angular", patterns: []string{"package.json"}},
		{name: "gin", patterns: []string{"go.mod"}},
		{name: "echo", patterns: []string{"go.mod"}},
		{name: "fiber", patterns: []string{"go.mod"}},
		{name: "gorm", patterns: []string{"go.mod"}},
		{name: "gin-gonic", patterns: []string{"go.mod"}},
		{name: "flask", patterns: []string{"requirements.txt", "setup.py"}},
		{name: "django", patterns: []string{"requirements.txt", "setup.py"}},
		{name: "fastapi", patterns: []string{"requirements.txt", "setup.py"}},
		{name: "express", patterns: []string{"package.json"}},
		{name: "nextjs", patterns: []string{"package.json"}},
		{name: "nuxt", patterns: []string{"package.json"}},
		{name: "junit", patterns: []string{"pom.xml", "build.gradle"}},
		{name: "mockito", patterns: []string{"pom.xml", "build.gradle"}},
		{name: "lombok", patterns: []string{"pom.xml", "build.gradle"}},
	}

	var frameworks []string
	seen := make(map[string]bool)

	for _, fs := range frameworkSignals {
		if seen[fs.name] {
			continue
		}

		// 检查对应配置文件中是否包含框架关键字
		for _, pattern := range fs.patterns {
			fullPath := filepath.Join(d.rootDir, pattern)
			if _, err := os.Stat(fullPath); err != nil {
				continue
			}

			if d.containsFrameworkKeyword(fullPath, fs.name) {
				if !seen[fs.name] {
					frameworks = append(frameworks, fs.name)
					seen[fs.name] = true
				}
				break
			}
		}
	}

	return frameworks
}

// containsFrameworkKeyword 在文件中搜索框架关键字
func (d *ProjectInfoDetector) containsFrameworkKeyword(filePath, framework string) bool {
	file, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer file.Close()

	lookup := frameworkToKeyword(framework)

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.ToLower(scanner.Text())
		if strings.Contains(line, lookup) {
			return true
		}
	}
	return false
}

// frameworkToKeyword 返回框架在配置文件中对应的关键字
func frameworkToKeyword(framework string) string {
	switch framework {
	case "spring":
		return "spring-framework"
	case "spring-boot":
		return "spring-boot"
	case "mybatis":
		return "mybatis"
	case "hibernate":
		return "hibernate"
	case "react":
		return "react"
	case "vue":
		return "vue"
	case "angular":
		return "angular"
	case "gin":
		return "gin-gonic/gin"
	case "gin-gonic":
		return "gin-gonic"
	case "echo":
		return "labstack/echo"
	case "fiber":
		return "gofiber/fiber"
	case "gorm":
		return "gorm.io/gorm"
	case "flask":
		return "flask"
	case "django":
		return "django"
	case "fastapi":
		return "fastapi"
	case "express":
		return "express"
	case "nextjs":
		return "next"
	case "nuxt":
		return "nuxt"
	case "junit":
		return "junit"
	case "mockito":
		return "mockito"
	case "lombok":
		return "lombok"
	default:
		return framework
	}
}

// estimateLoc 递归统计项目中的代码行数（排除隐藏目录、vendor、node_modules 等）
func (d *ProjectInfoDetector) estimateLoc() int {
	var totalLines int

	_ = filepath.WalkDir(d.rootDir, func(path string, de os.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		// 跳过目录
		if de.IsDir() {
			dirName := de.Name()
			// 跳过隐藏目录、依赖目录和构建产物
			if strings.HasPrefix(dirName, ".") ||
				dirName == "vendor" ||
				dirName == "node_modules" ||
				dirName == "target" ||
				dirName == "build" ||
				dirName == "dist" ||
				dirName == ".git" {
				return filepath.SkipDir
			}
			return nil
		}

		// 只统计源码文件
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".go", ".java", ".kt", ".py", ".js", ".ts", ".jsx", ".tsx",
			".rb", ".php", ".rs", ".swift", ".c", ".h", ".cpp", ".hpp",
			".cs", ".scala", ".gradle", ".kts", ".xml", ".yaml", ".yml",
			".json", ".sql", ".sh", ".bat", ".ps1", ".mod", ".sum":
		default:
			return nil
		}

		// 读取文件统计行数
		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		// 粗略统计非空行
		lines := strings.Split(string(content), "\n")
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				totalLines++
			}
		}
		return nil
	})

	return totalLines
}

// listRootEntries 列出项目根目录下的所有条目名
func (d *ProjectInfoDetector) listRootEntries() []string {
	entries, err := os.ReadDir(d.rootDir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// extractJavaVersionFromPom 从 pom.xml 中提取 Java 版本
func (d *ProjectInfoDetector) extractJavaVersionFromPom(pomPath string) string {
	content, err := os.ReadFile(pomPath)
	if err != nil {
		return ""
	}

	re := regexp.MustCompile(`<java\.version>([^<]+)</java\.version>`)
	if m := re.FindStringSubmatch(string(content)); m != nil {
		return m[1]
	}

	re2 := regexp.MustCompile(`<maven\.compiler\.source>([^<]+)</maven\.compiler\.source>`)
	if m := re2.FindStringSubmatch(string(content)); m != nil {
		return m[1]
	}

	re3 := regexp.MustCompile(`<java-version>([^<]+)</java-version>`)
	if m := re3.FindStringSubmatch(string(content)); m != nil {
		return m[1]
	}

	return ""
}

// extractVersionFromGradle 从 build.gradle 中提取 Java 版本
func (d *ProjectInfoDetector) extractVersionFromGradle(gradlePath string) string {
	content, err := os.ReadFile(gradlePath)
	if err != nil {
		return ""
	}

	re := regexp.MustCompile(`(?:sourceCompatibility|targetCompatibility)\s*=\s*['"]?([\w.]+)['"]?`)
	if m := re.FindStringSubmatch(string(content)); m != nil {
		return m[1]
	}

	return ""
}

// extractGoVersion 从 go.mod 中提取 Go 版本
func (d *ProjectInfoDetector) extractGoVersion(modPath string) string {
	content, err := os.ReadFile(modPath)
	if err != nil {
		return ""
	}

	re := regexp.MustCompile(`^go\s+(\S+)`)
	for _, line := range strings.Split(string(content), "\n") {
		if m := re.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

// extractNodeVersion 从 package.json 中提取 node/npm 版本信息
func (d *ProjectInfoDetector) extractNodeVersion(pkgPath string) string {
	content, err := os.ReadFile(pkgPath)
	if err != nil {
		return ""
	}

	// 尝试 engines.node
	re := regexp.MustCompile(`"node"\s*:\s*"([^"]+)"`)
	if m := re.FindStringSubmatch(string(content)); m != nil {
		return m[1]
	}

	return ""
}

// hasTypeScriptFiles 检查项目中是否包含 .ts 文件
func (d *ProjectInfoDetector) hasTypeScriptFiles() bool {
	found := false
	_ = filepath.WalkDir(d.rootDir, func(path string, de os.DirEntry, err error) error {
		if err != nil || found {
			return err
		}
		if de.IsDir() {
			name := de.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(de.Name(), ".ts") && !strings.HasSuffix(de.Name(), ".d.ts") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// inferLanguageFromFiles 根据项目中文件扩展名的频率推断语言
func (d *ProjectInfoDetector) inferLanguageFromFiles() string {
	extCount := make(map[string]int)

	_ = filepath.WalkDir(d.rootDir, func(path string, de os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if de.IsDir() {
			name := de.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext != "" {
			extCount[ext]++
		}
		return nil
	})

	// 按频率排序
	type extFreq struct {
		ext string
		cnt int
	}
	var sorted []extFreq
	for ext, cnt := range extCount {
		sorted = append(sorted, extFreq{ext, cnt})
	}
	// 简单选择排序取 top-1
	if len(sorted) == 0 {
		return ""
	}
	top := sorted[0]
	for _, ef := range sorted[1:] {
		if ef.cnt > top.cnt {
			top = ef
		}
	}

	switch top.ext {
	case ".go":
		return "go"
	case ".java":
		return "java"
	case ".py":
		return "python"
	case ".js":
		return "javascript"
	case ".ts":
		return "typescript"
	case ".kt":
		return "kotlin"
	case ".rs":
		return "rust"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".cs":
		return "csharp"
	case ".swift":
		return "swift"
	case ".cpp", ".c", ".h", ".hpp":
		return "cpp"
	default:
		return ""
	}
}

// inferBuildToolFromLanguage 根据语言推断默认构建工具
func (d *ProjectInfoDetector) inferBuildToolFromLanguage(lang string) string {
	switch lang {
	case "go":
		return "go"
	case "java":
		return "maven"
	case "python":
		return "pip"
	case "javascript", "typescript":
		return "npm"
	case "ruby":
		return "bundler"
	case "rust":
		return "cargo"
	case "php":
		return "composer"
	case "kotlin":
		return "gradle"
	case "swift":
		return "spm"
	default:
		return ""
	}
}

// DetectFromList 从 GitHub API 返回的文件名列表中检测项目信息（远程仓库用）
func (d *ProjectInfoDetector) DetectFromList(rootFiles []string) model.ProjectInfo {
	info := model.ProjectInfo{}

	for _, name := range rootFiles {
		baseName := strings.ToLower(filepath.Base(name))
		switch baseName {
		case "pom.xml":
			info.BuildTool = "maven"
			if info.Language == "" {
				info.Language = "java"
			}
		case "build.gradle", "build.gradle.kts":
			info.BuildTool = "gradle"
			if info.Language == "" {
				info.Language = "java"
			}
		case "go.mod":
			info.BuildTool = "go"
			info.Language = "go"
		case "package.json":
			info.BuildTool = "npm"
			if info.Language == "" {
				info.Language = "javascript"
			}
		case "cargo.toml":
			info.BuildTool = "cargo"
			if info.Language == "" {
				info.Language = "rust"
			}
		case "gemfile":
			info.BuildTool = "bundler"
			if info.Language == "" {
				info.Language = "ruby"
			}
		case "requirements.txt", "setup.py", "pyproject.toml":
			if info.BuildTool == "" {
				info.BuildTool = "pip"
			}
			if info.Language == "" {
				info.Language = "python"
			}
		case "composer.json":
			info.BuildTool = "composer"
			if info.Language == "" {
				info.Language = "php"
			}
		}
		if info.Language != "" && info.BuildTool != "" {
			break
		}
	}

	if info.Language == "" {
		// 从文件扩展名推断
		for _, name := range rootFiles {
			ext := strings.ToLower(filepath.Ext(name))
			switch ext {
			case ".go":
				info.Language = "go"
			case ".java":
				info.Language = "java"
			case ".py":
				info.Language = "python"
			case ".js":
				info.Language = "javascript"
			case ".ts":
				info.Language = "typescript"
			}
			if info.Language != "" {
				break
			}
		}
	}
	if info.BuildTool == "" {
		info.BuildTool = d.inferBuildToolFromLanguage(info.Language)
	}

	return info
}
