// Package runtime provides a runtime template factory and k8s objects adapter.
package runtime

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"go.uber.org/zap"
)

// TemplateFactory 运行时模版工厂，支持从目录加载YAML模版并进行placeholder替换
type TemplateFactory struct {
	templates map[string]*template.Template
	basePath  string
}

// NewTemplateFactory 创建一个新的模版工厂
func NewTemplateFactory(templateDir string) (*TemplateFactory, error) {
	// 检查目录是否存在
	if _, err := os.Stat(templateDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("template directory does not exist: %s", templateDir)
	}

	factory := &TemplateFactory{
		templates: make(map[string]*template.Template),
		basePath:  templateDir,
	}

	err := factory.loadTemplates()
	if err != nil {
		return nil, fmt.Errorf("failed to load templates: %w", err)
	}

	return factory, nil
}

// loadTemplates 从指定目录加载所有YAML模版文件
func (tf *TemplateFactory) loadTemplates() error {
	return filepath.WalkDir(tf.basePath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			zap.S().Errorf("failed to access path %s: %w", path, err)
			return nil // 忽略错误，继续处理其他文件
		}

		// 只处理.yaml和.yml文件
		if d.IsDir() || (!strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".yml")) {
			return nil
		}

		// 读取模版文件内容
		// #nosec G304 -- path is validated to be within basePath and only .yaml/.yml files are processed
		content, err := os.ReadFile(path)
		if err != nil {
			zap.S().Errorf("failed to read template file %s: %w", path, err)
			return nil // 忽略错误，继续处理其他文件
		}

		// 计算相对路径作为模版名称
		relPath, err := filepath.Rel(tf.basePath, path)
		if err != nil {
			zap.S().Errorf("failed to get relative path for %s: %w", path, err)
			return nil // 忽略错误，继续处理其他文件
		}

		// 移除文件扩展名作为模版名称
		templateName := strings.TrimSuffix(relPath, filepath.Ext(relPath))
		templateName = strings.ReplaceAll(templateName, string(os.PathSeparator), "/")

		// 创建Go模版并添加常用函数
		tmpl, err := template.New(templateName).Funcs(template.FuncMap{
			"default": func(defaultValue, value any) any {
				if value == nil || value == "" {
					return defaultValue
				}
				return value
			},
		}).Parse(string(content))
		if err != nil {
			zap.S().Errorf("failed to parse template %s: %w", templateName, err)
			return nil // 忽略错误，继续处理其他文件
		}

		tf.templates[templateName] = tmpl
		return nil
	})
}

// RenderTemplate 渲染指定的模版，使用提供的参数替换placeholder
// 如果有参数没有替换，需要返回错误
func (tf *TemplateFactory) RenderTemplate(templateName string, params map[string]any) ([]byte, error) {
	tmpl, exists := tf.templates[templateName]
	if !exists {
		return nil, fmt.Errorf("template %s not found", templateName)
	}

	var buf bytes.Buffer
	err := tmpl.Execute(&buf, params)
	if err != nil {
		return nil, fmt.Errorf("failed to execute template %s: %w", templateName, err)
	}

	result := buf.Bytes()

	// 检查是否有未替换的占位符
	if err := tf.checkUnreplacedPlaceholders(result); err != nil {
		return nil, fmt.Errorf("template %s has unreplaced placeholders: %w", templateName, err)
	}

	return result, nil
}

// checkUnreplacedPlaceholders 检查渲染结果中是否有未替换的占位符
func (tf *TemplateFactory) checkUnreplacedPlaceholders(content []byte) error {
	contentStr := string(content)

	// 检查常见的未替换占位符模式
	patterns := []string{
		`<no value>`,                       // Go template 默认输出
		`\{\{\.[A-Za-z_][A-Za-z0-9_]*\}\}`, // 未替换的 {{.VariableName}} 模式
	}

	for _, pattern := range patterns {
		matched, err := regexp.MatchString(pattern, contentStr)
		if err != nil {
			zap.S().Warnf("failed to check pattern %s: %v", pattern, err)
			continue
		}
		if matched {
			return fmt.Errorf("found unreplaced placeholder matching pattern: %s", pattern)
		}
	}

	return nil
}

// ListTemplates 列出所有可用的模版名称
func (tf *TemplateFactory) ListTemplates() []string {
	names := make([]string, 0, len(tf.templates))
	for name := range tf.templates {
		names = append(names, name)
	}
	return names
}

// HasTemplate 检查指定的模版是否存在
func (tf *TemplateFactory) HasTemplate(templateName string) bool {
	_, exists := tf.templates[templateName]
	return exists
}

// Reload 重新加载所有模版文件
func (tf *TemplateFactory) Reload() error {
	tf.templates = make(map[string]*template.Template)
	return tf.loadTemplates()
}
