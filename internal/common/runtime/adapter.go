package runtime

import "fmt"

// CRAdapter 定义了CR适配器的接口，用于不同场景（训练/推理）的CR对象转换
type CRAdapter interface {
	// BuildCR 根据模版渲染结果构建具体的CR对象
	BuildCR(templateBytes []byte, params map[string]any) (any, error)

	// GetResourceType 返回此适配器处理的资源类型
	GetResourceType() string

	// ValidateParams 验证参数是否符合要求
	ValidateParams(params map[string]any) error
}

// FactoryWithAdapter 带适配器的运行时工厂
type FactoryWithAdapter struct {
	templateFactory *TemplateFactory
	adapters        map[string]CRAdapter
}

// NewFactoryWithAdapter 创建带适配器的运行时工厂
func NewFactoryWithAdapter(templateDir string) (*FactoryWithAdapter, error) {
	factory, err := NewTemplateFactory(templateDir)
	if err != nil {
		return nil, err
	}

	return &FactoryWithAdapter{
		templateFactory: factory,
		adapters:        make(map[string]CRAdapter),
	}, nil
}

// RegisterAdapter 注册适配器
func (rf *FactoryWithAdapter) RegisterAdapter(resourceType string, adapter CRAdapter) {
	rf.adapters[resourceType] = adapter
}

// GenerateCR 生成CR对象
func (rf *FactoryWithAdapter) GenerateCR(
	templateName string,
	resourceType string,
	params map[string]any,
) (any, error) {
	// 获取适配器
	adapter, exists := rf.adapters[resourceType]
	if !exists {
		return nil, fmt.Errorf("no adapter registered for resource type: %s", resourceType)
	}

	// 验证参数
	if err := adapter.ValidateParams(params); err != nil {
		return nil, fmt.Errorf("parameter validation failed: %w", err)
	}

	// 渲染模版
	templateBytes, err := rf.templateFactory.RenderTemplate(templateName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to render template: %w", err)
	}

	// 使用适配器构建CR
	cr, err := adapter.BuildCR(templateBytes, params)
	if err != nil {
		return nil, fmt.Errorf("failed to build CR: %w", err)
	}

	return cr, nil
}

// GetTemplateBytes 获取渲染后的模版字节数组（用于直接操作bytes的场景）
func (rf *FactoryWithAdapter) GetTemplateBytes(templateName string, params map[string]any) ([]byte, error) {
	return rf.templateFactory.RenderTemplate(templateName, params)
}

// ListTemplates 列出可用模版
func (rf *FactoryWithAdapter) ListTemplates() []string {
	return rf.templateFactory.ListTemplates()
}

// ListAdapters 列出已注册的适配器
func (rf *FactoryWithAdapter) ListAdapters() []string {
	types := make([]string, 0, len(rf.adapters))
	for resourceType := range rf.adapters {
		types = append(types, resourceType)
	}
	return types
}
