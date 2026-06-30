请严格按以下 JSON 格式输出审查结果，不要包含其他内容：

{
  "items": [
    {
      "line": <行号>,
      "title": "<问题标题（15字以内）>",
      "description": "<问题描述>",
      "suggestion": "<修复建议>",
      "suggestedCode": "<建议代码（可选）>",
      "severity": "<critical|high|medium|low>",
      "confidence": <0-100>,
      "references": ["<参考链接或文件路径>"]
    }
  ]
}
