package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type ReadGoFileInput struct {
	FilePath string `json:"file_path" jsonschema:"description=The absolute or relative path to the .go file to read"`
}

type ReadGoFileOutput struct {
	Success  bool   `json:"success" jsonschema:"description=Whether the file was read successfully"`
	FileName string `json:"file_name" jsonschema:"description=The name of the file"`
	Content  string `json:"content" jsonschema:"description=The full content of the .go file"`
	LineNum  int    `json:"line_num" jsonschema:"description=Number of lines in the file"`
	Error    string `json:"error,omitempty" jsonschema:"description=Error message if reading failed"`
}

// NewReadGoFileTool creates a tool that reads and returns the content of a .go file
func NewReadGoFileTool() tool.InvokableTool {
	t, err := utils.InferOptionableTool(
		"read_go_file",
		"Read the content of a .go source file for code review. Returns the full file content, file name, and line count. Use this tool when you need to examine a Go source file to analyze its code quality, find bugs, or provide review suggestions.",
		func(ctx context.Context, input *ReadGoFileInput, opts ...tool.Option) (output string, err error) {
			log.Printf("Reading Go file: %s", input.FilePath)

			content, err := os.ReadFile(input.FilePath)
			if err != nil {
				errOutput := ReadGoFileOutput{
					Success: false,
					Error:   fmt.Sprintf("failed to read file: %v", err),
				}
				jsonBytes, _ := json.MarshalIndent(errOutput, "", "  ")
				return string(jsonBytes), nil
			}

			contentStr := string(content)
			lineNum := 0
			for _, c := range contentStr {
				if c == '\n' {
					lineNum++
				}
			}

			output := ReadGoFileOutput{
				Success:  true,
				FileName: input.FilePath,
				Content:  contentStr,
				LineNum:  lineNum,
			}
			jsonBytes, _ := json.MarshalIndent(output, "", "  ")
			log.Printf("Read Go file: %s, %d lines", input.FilePath, lineNum)
			return string(jsonBytes), nil
		})
	if err != nil {
		log.Fatal(err)
	}
	return t
}
