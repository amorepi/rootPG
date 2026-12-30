package dashboard

import (
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
)

// ToolButton definisce lo scheletro per i pulsanti di utility e database
type ToolButton struct {
	Href  string
	Label string
}

func GetToolButtons() []ToolButton {
	return []ToolButton{
		{Href: "/dashboard/structure", Label: "Struttura Progetto"},
		{Href: "/dashboard/view-changelog", Label: "Changelog"},
		{Href: "/mail-test", Label: "Invio email"},
		{Href: "/dashboard/health", Label: "Health Check"},
		{Href: "/dashboard/logs", Label: "Log Errori"},
		{Href: "/test-panic", Label: "Test Panic 500"},
		{Href: "/test-runtime-error", Label: "runtime error"},
	}
}

func BuildProjectTree(projectName string) string {
	var sb strings.Builder
	sb.WriteString(projectName)
	sb.WriteString("/\n")
	sb.WriteString(buildTreeRecursive(".", ""))
	return sb.String()
}

func buildTreeRecursive(dirPath, prefix string) string {
	var output strings.Builder
	files, err := os.ReadDir(dirPath)
	if err != nil {
		return prefix + " [Errore di lettura directory]\n"
	}

	var filteredFiles []os.DirEntry
	for _, f := range files {
		nome := f.Name()
		if nome == "node_modules" || nome == ".git" || nome == ".gitignore" || nome == ".DS_Store" || nome == ".env" || nome == "bin" {
			continue
		}
		filteredFiles = append(filteredFiles, f)
	}

	for index, file := range filteredFiles {
		fullPath := filepath.Join(dirPath, file.Name())
		isLast := index == len(filteredFiles)-1
		marker := "├── "
		if isLast {
			marker = "└── "
		}

		output.WriteString(fmt.Sprintf("%s%s%s\n", prefix, marker, file.Name()))

		if file.IsDir() {
			newPrefix := prefix + "│   "
			if isLast {
				newPrefix = prefix + "    "
			}
			output.WriteString(buildTreeRecursive(fullPath, newPrefix))
		}
	}
	return output.String()
}

func ReadAndFormatMarkdown(filename string) (template.HTML, error) {
	content, err := os.ReadFile(filename)
	if err != nil {
		return "", err
	}
	escaped := template.HTMLEscapeString(string(content))
	return template.HTML("<pre class=\"bg-white p-3 border rounded shadow-sm font-monospace\" style=\"white-space: pre-wrap;\">" + escaped + "</pre>"), nil
}
