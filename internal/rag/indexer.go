package rag

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

// CodeIndexer parses Java source files from a repository, generates embeddings,
// and indexes them into Milvus for semantic code search.
type CodeIndexer struct {
	embeddingService *EmbeddingService
	milvusClient     *MilvusClient
	batchSize        int
}

// IndexableChunk represents a single unit of code to be indexed.
type IndexableChunk struct {
	FilePath   string
	TypeName   string
	MethodName string
	Code       string
	Language   string
	StartLine  int
	EndLine    int
}

// NewCodeIndexer creates a new CodeIndexer.
func NewCodeIndexer(embeddingSvc *EmbeddingService, milvusCli *MilvusClient, batchSize int) *CodeIndexer {
	if batchSize <= 0 {
		batchSize = 10
	}
	return &CodeIndexer{
		embeddingService: embeddingSvc,
		milvusClient:     milvusCli,
		batchSize:        batchSize,
	}
}

// IndexRepository scans a repository root for Java files, parses them into chunks,
// generates embeddings in batches, and indexes them into Milvus.
func (ci *CodeIndexer) IndexRepository(ctx context.Context, repoRoot string) (int, error) {
	chunks, err := ci.parseJavaFiles(repoRoot)
	if err != nil {
		return 0, fmt.Errorf("failed to parse Java files: %w", err)
	}
	if len(chunks) == 0 {
		return 0, nil
	}

	totalIndexed, err := ci.indexChunks(ctx, chunks)
	if err != nil {
		return totalIndexed, fmt.Errorf("failed to index chunks: %w", err)
	}
	return totalIndexed, nil
}

// parseJavaFiles walks the directory tree and extracts code chunks from Java files.
func (ci *CodeIndexer) parseJavaFiles(root string) ([]IndexableChunk, error) {
	var chunks []IndexableChunk

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			// Skip common build/output directories
			dirName := info.Name()
			if dirName == "target" || dirName == "build" || dirName == ".git" ||
				dirName == "node_modules" || dirName == ".mvn" || dirName == ".gradle" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(info.Name(), ".java") {
			return nil
		}

		fileChunks, err := parseJavaFile(path)
		if err != nil {
			// Log but don't fail the entire indexing
			fmt.Fprintf(os.Stderr, "warning: failed to parse %s: %v\n", path, err)
			return nil
		}
		chunks = append(chunks, fileChunks...)
		return nil
	})

	if err != nil {
		return nil, err
	}
	return chunks, nil
}

// parseJavaFile reads a Java file and splits it into method-level code chunks.
func parseJavaFile(path string) ([]IndexableChunk, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// Determine class name from file name
	className := strings.TrimSuffix(filepath.Base(path), ".java")
	// Also try to extract class declaration from content
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "public class ") || strings.HasPrefix(trimmed, "class ") {
			parts := strings.Fields(trimmed)
			for i, p := range parts {
				if p == "class" && i+1 < len(parts) {
					// Remove generic params and implements/extends
					rawName := parts[i+1]
					if idx := strings.Index(rawName, "<"); idx > 0 {
						rawName = rawName[:idx]
					}
					className = rawName
					break
				}
			}
			break
		}
	}

	// Simple method-level chunking: detect method declarations
	relPath := path // caller should compute relative path
	chunks := extractMethodChunks(lines, className, relPath)
	if len(chunks) == 0 {
		// If no methods found, index the whole file as one chunk
		chunks = append(chunks, IndexableChunk{
			FilePath:   relPath,
			TypeName:   className,
			MethodName: "",
			Code:       strings.Join(lines, "\n"),
			Language:   "Java",
			StartLine:  1,
			EndLine:    len(lines),
		})
	}
	return chunks, nil
}

// extractMethodChunks parses lines to find method declarations and their bodies.
func extractMethodChunks(lines []string, typeName, filePath string) []IndexableChunk {
	var chunks []IndexableChunk
	depth := 0
	methodStart := -1
	braceCount := 0

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip comments and annotations
		if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*") ||
			strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "@") {
			continue
		}

		if methodStart < 0 {
			// Look for method declarations
			if isMethodDeclaration(trimmed) {
				methodStart = i
				braceCount = 0
				// Count braces on this line
				braceCount += strings.Count(line, "{")
				braceCount -= strings.Count(line, "}")
				if braceCount > 0 {
					depth = braceCount
				} else {
					// Single-line method
					methodName := extractMethodName(trimmed)
					chunks = append(chunks, IndexableChunk{
						FilePath:   filePath,
						TypeName:   typeName,
						MethodName: methodName,
						Code:       line,
						Language:   "Java",
						StartLine:  i + 1,
						EndLine:    i + 1,
					})
					methodStart = -1
				}
			}
		} else {
			braceCount += strings.Count(line, "{")
			braceCount -= strings.Count(line, "}")
			if braceCount <= 0 {
				// Method body ended
				methodName := extractMethodName(lines[methodStart])
				code := strings.Join(lines[methodStart:i+1], "\n")
				chunks = append(chunks, IndexableChunk{
					FilePath:   filePath,
					TypeName:   typeName,
					MethodName: methodName,
					Code:       code,
					Language:   "Java",
					StartLine:  methodStart + 1,
					EndLine:    i + 1,
				})
				methodStart = -1
				braceCount = 0
			}
		}
	}

	return chunks
}

// isMethodDeclaration checks if a line looks like a Java method declaration.
func isMethodDeclaration(line string) bool {
	// Must contain parentheses (method parameters)
	if !strings.Contains(line, "(") || !strings.Contains(line, ")") {
		return false
	}
	// Must not be a control flow keyword
	controlKeywords := []string{"if", "for", "while", "switch", "catch", "synchronized"}
	for _, kw := range controlKeywords {
		if strings.HasPrefix(line, kw) || strings.HasPrefix(line, "else "+kw) {
			return false
		}
	}
	// Should have return type or access modifier patterns
	signals := []string{"public ", "private ", "protected ", " static ", " void ", " final "}
	for _, sig := range signals {
		if strings.Contains(line, sig) {
			return true
		}
	}
	// Also catch methods that start with a type name (less reliable)
	return false
}

// extractMethodName extracts the method name from a declaration line.
func extractMethodName(line string) string {
	// Remove annotations and access modifiers
	clean := line
	for _, prefix := range []string{"@Override ", "@Deprecated ", "@SuppressWarnings"} {
		clean = strings.TrimPrefix(clean, prefix)
	}

	// Find the opening paren and work backwards
	if idx := strings.Index(clean, "("); idx > 0 {
		// Get the text before the paren
		beforeParen := strings.TrimSpace(clean[:idx])
		parts := strings.Fields(beforeParen)
		if len(parts) > 0 {
			name := parts[len(parts)-1]
			// Clean up generic returns
			name = strings.TrimRight(name, ">")
			if idx := strings.LastIndex(name, "."); idx >= 0 {
				name = name[idx+1:]
			}
			return name
		}
	}
	return ""
}

// IndexChunks indexes pre-built code chunks into Milvus.
func (ci *CodeIndexer) IndexChunks(ctx context.Context, chunks []IndexableChunk) (int, error) {
	if len(chunks) == 0 {
		return 0, nil
	}
	return ci.indexChunks(ctx, chunks)
}

// indexChunks batches chunks, generates embeddings, and inserts into Milvus.
func (ci *CodeIndexer) indexChunks(ctx context.Context, chunks []IndexableChunk) (int, error) {
	totalIndexed := 0

	for i := 0; i < len(chunks); i += ci.batchSize {
		end := i + ci.batchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		batch := chunks[i:end]

		// Prepare texts for embedding
		texts := make([]string, len(batch))
		for j, chunk := range batch {
			texts[j] = chunk.Code
		}

		// Generate embeddings
		embeddings, err := ci.embeddingService.BatchEmbed(texts)
		if err != nil {
			return totalIndexed, fmt.Errorf("failed to embed batch %d: %w", i/ci.batchSize, err)
		}

		// Build Milvus columns
		filePaths := make([]string, len(batch))
		classNames := make([]string, len(batch))
		methodNames := make([]string, len(batch))
		codes := make([]string, len(batch))
		languages := make([]string, len(batch))
		startLines := make([]int64, len(batch))
		endLines := make([]int64, len(batch))
		vectors := make([]entity.FloatVector, len(batch))

		for j, chunk := range batch {
			filePaths[j] = chunk.FilePath
			classNames[j] = chunk.TypeName
			methodNames[j] = chunk.MethodName
			codes[j] = chunk.Code
			languages[j] = chunk.Language
			startLines[j] = int64(chunk.StartLine)
			endLines[j] = int64(chunk.EndLine)
			vectors[j] = entity.FloatVector(NormalizeVector(embeddings[j]))
		}

		// Convert to []entity.Vector interface
		vecs := make([]entity.Vector, len(vectors))
		for j, v := range vectors {
			vecs[j] = v
		}

		count, err := ci.milvusClient.Insert(ctx, filePaths, classNames, methodNames, codes, languages, startLines, endLines, vecs)
		if err != nil {
			return totalIndexed, fmt.Errorf("failed to insert batch %d: %w", i/ci.batchSize, err)
		}
		totalIndexed += int(count)
	}

	return totalIndexed, nil
}
