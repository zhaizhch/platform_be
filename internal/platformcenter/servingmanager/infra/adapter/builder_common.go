// Package adapter provides a k8s objects adapter for ServingTask.
package adapter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/dataplane"
	"gitlab.bjuci.io/platform-be/internal/common/faulttolerance"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	dsconst "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
	quotaapi "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	runtimemanager "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	k8score "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

const (
	appServiceIDLabel = "aipilot.bjuci.io/id"

	// Label and gateway header string values (goconst).
	labelValueTrue  = "true"
	labelValueFalse = "false"
)

// 注入到 APP 容器的环境变量，便于在 user_command / 启动脚本中拼 ROOT_URL 等（创建任务后即可用，无需先拿到 UUID 再改配）。
const (
	EnvAIPilotGatewayEndpoint   = "AIPILOT_GATEWAY_ENDPOINT"     // 如 https://dev.example.com，无末尾 /
	EnvAIPilotAppHTTPPathPrefix = "AIPILOT_APP_HTTP_PATH_PREFIX" // 如 /apps/agent/<task_id>
	EnvAIPilotAppPublicBaseURL  = "AIPILOT_APP_PUBLIC_BASE_URL"  // Endpoint + PathPrefix，无末尾 /
)

// shouldExposeMetrics determines whether the task should expose prometheus metrics
func shouldExposeMetrics(ctx *ServingContext) bool {
	if ctx == nil || ctx.Task == nil {
		return false
	}
	taskType := api.ServingTaskType(ctx.Task.TaskType)

	// If the user explicitly configured exposing metrics, respect that
	if ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil &&
		ctx.Task.ServingConfig.CustomBackend.ExposeMetrics != nil {
		return *ctx.Task.ServingConfig.CustomBackend.ExposeMetrics
	}

	// Otherwise return the default for the given task type
	return taskType.ShouldExposeMetrics()
}

// resolveTaskRuntimeType 返回任务对应的运行时类型标签
func resolveTaskRuntimeType(task *api.ServingTaskPO) types.RuntimeType {
	if task != nil && api.ServingTaskType(task.TaskType).IsApp() {
		return types.RuntimeTypeApplication
	}
	return types.RuntimeTypeInfer
}

// buildBaseObjectLabels 构建通用对象 labels
// 注意: workload-id 和 job-id 会被 JM 自动注入
func buildBaseObjectLabels(ctx *ServingContext) map[string]string {
	labels := map[string]string{
		types.PrometheusRuntimeLabel: resolveTaskRuntimeType(ctx.Task),
	}
	if shouldExposeMetrics(ctx) {
		labels[types.PrometheusDiscoveryLabel] = labelValueTrue
	}
	return labels
}

// buildCustomServiceSelector 构建 custom backend Service 的 selector
func buildCustomServiceSelector(ctx *ServingContext, svcName string) map[string]string {
	if ctx != nil && ctx.Task != nil && api.ServingTaskType(ctx.Task.TaskType).IsApp() {
		return map[string]string{
			appServiceIDLabel:            ctx.Task.ID.String(),
			types.PrometheusRuntimeLabel: types.RuntimeTypeApplication,
		}
	}
	return map[string]string{
		types.ServedModelIDLabel: svcName,
	}
}

// BuildService builds a service for AIbrix/vLLM serving tasks.
// Uses fixed port 8000 for serve port (AIbrix standard).
func BuildService(ctx *ServingContext) *k8score.Service {
	svcName := servedModelName(ctx.Task) // AIbrix limitation (名字必须和模型一致)

	// 构建 labels（包含 Prometheus 相关的 workload-id 和 job-id，如果需要的话）
	labels := buildBaseObjectLabels(ctx)
	labels[types.ServedModelIDLabel] = svcName
	labels[types.ServedModelAibrixLabel] = svcName

	// 根据是否暴露 metrics 来决定是否添加 annotations
	var annotations map[string]string
	if shouldExposeMetrics(ctx) {
		annotations = map[string]string{
			AnnotationPrometheusPort:   fmt.Sprintf("%d", DefaultServicePort),
			AnnotationPrometheusPath:   DefaultMetricsPath,
			AnnotationPrometheusScheme: "http",
		}
	}

	return &k8score.Service{
		ObjectMeta: k8smeta.ObjectMeta{
			Name:        svcName,
			Namespace:   ctx.Namespace,
			Labels:      labels,
			Annotations: annotations,
		},
		Spec: k8score.ServiceSpec{
			Ports: []k8score.ServicePort{
				{
					Name:       "metrics",
					Port:       DefaultServicePort,
					Protocol:   k8score.ProtocolTCP,
					TargetPort: intstr.FromInt(DefaultServicePort),
				},
			},
			Selector: map[string]string{
				types.ServedModelAibrixLabel: svcName,
			},
			Type: k8score.ServiceTypeClusterIP,
		},
	}
}

// BuildCustomService builds a service for custom backend serving tasks.
// 端口策略：
// - 如果业务端口 == metrics 端口：只创建一个 "metrics" 端口
// - 如果业务端口 != metrics 端口：创建两个端口 "serve"（业务）和 "metrics"（采集）
func BuildCustomService(ctx *ServingContext) *k8score.Service {
	if ctx == nil || ctx.Task == nil {
		return nil
	}
	svcName := customBackendGatewayServiceName(ctx.Task)

	// 获取自定义后端的配置
	servicePort, metricsPort, metricsPath := resolveCustomBackendPorts(ctx)

	// 构建 labels（包含 Prometheus 相关的 workload-id 和 job-id）
	labels := buildBaseObjectLabels(ctx)
	if api.ServingTaskType(ctx.Task.TaskType).IsApp() {
		labels[appServiceIDLabel] = ctx.Task.ID.String()
	} else {
		labels[types.ServedModelIDLabel] = svcName
		labels[types.ServedModelAibrixLabel] = svcName
	}

	// 构建端口列表
	var ports []k8score.ServicePort

	if servicePort == metricsPort {
		// 情况1：业务端口 == metrics 端口，只创建一个 metrics 端口
		ports = []k8score.ServicePort{
			{
				Name:       "metrics",
				Port:       metricsPort,
				Protocol:   k8score.ProtocolTCP,
				TargetPort: intstr.FromInt(int(metricsPort)),
			},
		}
	} else {
		// 情况2：业务端口 != metrics 端口，创建两个端口
		ports = []k8score.ServicePort{
			{
				Name:       "serve",
				Port:       servicePort,
				Protocol:   k8score.ProtocolTCP,
				TargetPort: intstr.FromInt(int(servicePort)),
			},
			{
				Name:       "metrics",
				Port:       metricsPort,
				Protocol:   k8score.ProtocolTCP,
				TargetPort: intstr.FromInt(int(metricsPort)),
			},
		}
	}

	// 追加 ExtraServicePorts（APP 间内部通信端口）
	if ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil {
		for _, ep := range ctx.Task.ServingConfig.CustomBackend.ExtraServicePorts {
			proto := k8score.ProtocolTCP
			if ep.Protocol == "UDP" {
				proto = k8score.ProtocolUDP
			}
			ports = append(ports, k8score.ServicePort{
				Name:       ep.Name,
				Port:       ep.Port,
				Protocol:   proto,
				TargetPort: intstr.FromInt(int(ep.Port)),
			})
		}
	}

	// 根据是否暴露 metrics 来决定是否添加 annotations
	var annotations map[string]string
	if shouldExposeMetrics(ctx) {
		annotations = map[string]string{
			AnnotationPrometheusPort:   fmt.Sprintf("%d", metricsPort),
			AnnotationPrometheusPath:   metricsPath,
			AnnotationPrometheusScheme: "http",
		}
	}

	return &k8score.Service{
		ObjectMeta: k8smeta.ObjectMeta{
			Name:        svcName,
			Namespace:   ctx.Namespace,
			Labels:      labels,
			Annotations: annotations,
		},
		Spec: k8score.ServiceSpec{
			Ports:    ports,
			Selector: buildCustomServiceSelector(ctx, svcName),
			Type:     k8score.ServiceTypeClusterIP,
		},
	}
}

// resolveCustomBackendPorts 获取自定义后端的业务端口、metrics 端口和路径
func resolveCustomBackendPorts(ctx *ServingContext) (servicePort int32, metricsPort int32, metricsPath string) {
	// 默认值
	servicePort = DefaultServicePort
	metricsPort = DefaultServicePort
	metricsPath = DefaultMetricsPath

	if ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil {
		cb := ctx.Task.ServingConfig.CustomBackend

		// 获取业务端口
		if cb.ServicePort > 0 {
			servicePort = cb.ServicePort
		}

		// 获取 metrics 端口（如果未指定，复用业务端口）
		if cb.MetricsPort > 0 {
			metricsPort = cb.MetricsPort
		} else {
			metricsPort = servicePort
		}

		// 获取 metrics 路径
		if cb.MetricsPath != "" {
			metricsPath = cb.MetricsPath
		}
	}

	return servicePort, metricsPort, metricsPath
}

// BuildHTTPRoute builds HTTPRoute object(s) for custom backend tasks.
// Returns nil when no HTTPRoute is needed (for example, predefined runtimes without custom backend).
//
// 路由规则说明：
//  1. INFERENCE 任务对外暴露为 `/serving/<served_name>/...`
//  2. APP 任务对外暴露为 `/apps/<task_id>/...` 或 `/apps/{labelstudio|jupyter|agent}/<task_id>/...`
//  3. 默认（custom_backend.gateway_strip_prefix=true）网关会 rewrite 剥掉入口前缀，后端看到 infer_path 下的业务路径；
//     gateway_strip_prefix=false 时路径原样转发（如 Jupyter + ServerApp.base_url）。app_hostname 路由始终不 rewrite。
//
// 协议说明：
// - OpenAI 协议默认使用 `/v1`
// - Custom 协议使用 `infer_path` / `extra_infer_paths`
// - 路径中的 `{model-id}`、`{app-id}` 等占位符会根据当前路由主键替换
//
// 示例：
// - inference + openai: `/serving/qwen-32b/v1/chat/completions` -> `/v1/chat/completions`
// - app + custom: `/apps/<task_id>/ui` 或 `/apps/labelstudio/<task_id>/ui` -> `/ui`
//
// APP 专用访问域名（由平台写入 app_hostname，形如 app-<hex>-<hex>.<dataplane host>）：
// - 额外生成一条 HTTPRoute，仅匹配该 Host，按 infer 路径前缀直接转发（不做 URL rewrite）
//
// APP 鉴权与 ext_proc：HTTPRoute 标签 aipilot.bjuci.io/app-ext-proc=true|false；EnvoyExtensionPolicy 仅对 true 挂 ext_proc。
// 主入口 APP 规则（strip 为 true）：Set X-Aipilot-App-Task-Id 与 X-Aipilot-Gateway-Strip-Prefix 供 inferproxy。
func BuildHTTPRoute(ctx *ServingContext) ([]k8smeta.Object, error) {
	if ctx.Task.ServingConfig == nil || ctx.Task.ServingConfig.CustomBackend == nil {
		return nil, nil
	}

	cb := ctx.Task.ServingConfig.CustomBackend
	protocol := cb.GetEffectiveProtocol()

	// 获取有效的推理路径
	// - OpenAI 协议：默认返回 ["/v1"]
	// - Custom 协议：必须提供 infer_paths
	inferPaths := cb.GetEffectiveInferPaths()
	if len(inferPaths) == 0 {
		// Custom 协议必须提供 infer_paths
		if protocol == "custom" {
			return nil, fmt.Errorf("infer_paths is required when protocol is 'custom'")
		}
		// 其他情况（理论上不应该发生，因为 GetEffectiveInferPaths 会返回默认值）
		return nil, nil
	}

	svcName := customBackendGatewayServiceName(ctx.Task)
	servicePort := cb.GetEffectiveServicePort()
	gatewayName, gatewayNamespace := getGatewayConfig(ctx)
	gatewayRouteMeta := resolveGatewayRouteMeta(ctx)
	isApp := api.ServingTaskType(ctx.Task.TaskType).IsApp()
	var gatewayBasePath string
	if isApp {
		gatewayBasePath = appGatewayBasePath(gatewayRouteMeta)
	} else {
		gatewayBasePath = fmt.Sprintf("%s/%s", gatewayRouteMeta.PathPrefix, gatewayRouteMeta.RouteKey)
	}

	rules, err := buildHTTPRouteRules(
		cb,
		svcName,
		gatewayRouteMeta.RouteKey,
		servicePort,
		gatewayBasePath,
		ctx.Namespace,
		isApp,
	)
	if err != nil {
		return nil, err
	}

	httpRoute := newHTTPRouteBoundToGateway(
		svcName, ctx.Namespace, gatewayName, gatewayNamespace,
		httpRouteGatewayLabels(ctx.Task),
		httpRouteHostnamesFromDataplane(ctx),
		rules,
	)
	out := []k8smeta.Object{httpRoute}

	if isApp {
		customObj, err := appDedicatedHostnameHTTPRouteIfAny(
			ctx, cb, svcName, gatewayName, gatewayNamespace,
			gatewayRouteMeta.RouteKey, servicePort,
		)
		if err != nil {
			return nil, err
		}
		if customObj != nil {
			out = append(out, customObj)
		}
	}

	return out, nil
}

func httpRouteHostnamesFromDataplane(ctx *ServingContext) []gatewayv1.Hostname {
	if ctx.CommonCfg == nil || ctx.CommonCfg.Dataplane.Endpoint == "" {
		return nil
	}
	fqdn := extractFQDNFromEndpoint(ctx.CommonCfg.Dataplane.Endpoint)
	if fqdn == "" {
		return nil
	}
	return []gatewayv1.Hostname{gatewayv1.Hostname(fqdn)}
}

// httpRouteGatewayLabels builds HTTPRoute metadata labels: runtime-type plus app-ext-proc for APP tasks.
func httpRouteGatewayLabels(task *api.ServingTaskPO) map[string]string {
	labels := map[string]string{
		types.PrometheusRuntimeLabel: resolveTaskRuntimeType(task),
	}
	if task != nil && api.ServingTaskType(task.TaskType).IsApp() {
		var cb *api.CustomBackendConfig
		if task.ServingConfig != nil {
			cb = task.ServingConfig.CustomBackend
		}
		if effectiveAppAuthModeForGateway(cb) == dataplane.AppAuthModePlatform {
			labels[types.AppGatewayExtProcLabel] = labelValueTrue
		} else {
			labels[types.AppGatewayExtProcLabel] = labelValueFalse
		}
	}
	return labels
}

func newHTTPRouteBoundToGateway(
	svcName, namespace, gatewayName, gatewayNamespace string,
	labels map[string]string,
	hostnames []gatewayv1.Hostname,
	rules []gatewayv1.HTTPRouteRule,
) *gatewayv1.HTTPRoute {
	return &gatewayv1.HTTPRoute{
		TypeMeta: k8smeta.TypeMeta{
			APIVersion: "gateway.networking.k8s.io/v1",
			Kind:       "HTTPRoute",
		},
		ObjectMeta: k8smeta.ObjectMeta{
			Name:      svcName,
			Namespace: namespace,
			Labels:    labels,
		},
		Spec: gatewayv1.HTTPRouteSpec{
			CommonRouteSpec: gatewayv1.CommonRouteSpec{
				ParentRefs: []gatewayv1.ParentReference{{
					Name:      gatewayv1.ObjectName(gatewayName),
					Namespace: (*gatewayv1.Namespace)(&gatewayNamespace),
				}},
			},
			Hostnames: hostnames,
			Rules:     rules,
		},
	}
}

func appDedicatedHostnameHTTPRouteIfAny(
	ctx *ServingContext,
	cb *api.CustomBackendConfig,
	svcName, gatewayName, gatewayNamespace, routeKey string,
	servicePort int32,
) (k8smeta.Object, error) {
	customHost := strings.TrimSpace(cb.AppHostname)
	if customHost == "" {
		return nil, nil
	}
	directRules, err := buildHTTPRouteRulesNoRewrite(cb, svcName, routeKey, servicePort, ctx.Namespace)
	if err != nil {
		return nil, err
	}
	route := newHTTPRouteBoundToGateway(
		svcName+"-custom-host", ctx.Namespace, gatewayName, gatewayNamespace,
		httpRouteGatewayLabels(ctx.Task),
		[]gatewayv1.Hostname{gatewayv1.Hostname(customHost)},
		directRules,
	)
	return route, nil
}

// getGatewayConfig 获取 Gateway 配置
func getGatewayConfig(ctx *ServingContext) (name, namespace string) {
	name = "default"
	if ctx.CommonCfg != nil && ctx.CommonCfg.Dataplane.GatewayName != "" {
		name = ctx.CommonCfg.Dataplane.GatewayName
	}
	namespace = ctx.Namespace
	return name, namespace
}

type gatewayRouteMeta struct {
	PathPrefix  string
	KindSegment string // APP only: labelstudio | jupyter | agent | ""
	RouteKey    string
}

func appGatewayBasePath(meta gatewayRouteMeta) string {
	if meta.KindSegment == "" {
		return fmt.Sprintf("%s/%s", meta.PathPrefix, meta.RouteKey)
	}
	return fmt.Sprintf("%s/%s/%s", meta.PathPrefix, meta.KindSegment, meta.RouteKey)
}

// resolveGatewayRouteMeta 解析 Gateway 路由元信息
// - INFERENCE 使用 served_name，对外暴露为 /serving/<served_name>/...
// - APP 使用 task_id，对外为 /apps/<task_id>/... 或 /apps/<kind>/<task_id>/...
func resolveGatewayRouteMeta(ctx *ServingContext) gatewayRouteMeta {
	if ctx == nil || ctx.Task == nil {
		return gatewayRouteMeta{}
	}
	if api.ServingTaskType(ctx.Task.TaskType).IsApp() {
		tt := api.ServingTaskType(ctx.Task.TaskType)
		return gatewayRouteMeta{
			PathPrefix:  DefaultGatewayAppPathPrefix,
			KindSegment: tt.AppGatewayKindSegment(),
			RouteKey:    ctx.Task.ID.String(),
		}
	}

	pathPrefix := DefaultGatewayInferPathPrefix
	if ctx.CommonCfg != nil && ctx.CommonCfg.Dataplane.InferURLPrefix != "" {
		pathPrefix = ctx.CommonCfg.Dataplane.InferURLPrefix
	}
	return gatewayRouteMeta{
		PathPrefix: pathPrefix,
		RouteKey:   servedModelName(ctx.Task),
	}
}

// extractFQDNFromEndpoint 从 endpoint URL 中提取 FQDN（hostname）
// 例如: "https://gateway.example.com" -> "gateway.example.com"
//
//	"https://fqdn" -> "fqdn"
//	"http://localhost:8080" -> "localhost"
func extractFQDNFromEndpoint(endpoint string) string {
	return dataplane.HostnameFromEndpoint(endpoint)
}

// buildHTTPRouteRules 构建 HTTPRoute 规则列表
func buildHTTPRouteRules(
	cb *api.CustomBackendConfig,
	svcName string,
	routeKey string,
	servicePort int32,
	gatewayBasePath string,
	namespace string,
	isApp bool,
) ([]gatewayv1.HTTPRouteRule, error) {
	inferPaths := cb.GetEffectiveInferPaths()
	if len(inferPaths) == 0 {
		return nil, fmt.Errorf("no infer paths defined for custom backend")
	}

	pathMatchType := gatewayv1.PathMatchPathPrefix
	authBypassPathPrefixes := ""
	gatewayStripPrefix := true
	if isApp {
		authBypassPathPrefixes = appAuthBypassPathPrefixesHeaderValue(cb)
		gatewayStripPrefix = cb.EffectiveGatewayStripPrefix()
	}

	rules := make([]gatewayv1.HTTPRouteRule, 0, len(inferPaths))
	for _, inferPath := range inferPaths {
		var rule gatewayv1.HTTPRouteRule
		if isApp && !gatewayStripPrefix {
			rule = createHTTPRouteRuleAppNoURLRewrite(
				inferPath,
				routeKey,
				svcName,
				servicePort,
				gatewayBasePath,
				pathMatchType,
				namespace,
				authBypassPathPrefixes,
			)
		} else {
			rule = createHTTPRouteRule(
				inferPath,
				routeKey,
				svcName,
				servicePort,
				gatewayBasePath,
				pathMatchType,
				namespace,
				authBypassPathPrefixes,
				isApp,
				routeKey,
				gatewayStripPrefix && isApp,
			)
		}
		rules = append(rules, rule)
	}

	return rules, nil
}

// effectiveAppAuthModeForGateway maps custom_backend.auth_mode (HTTPRoute label app-ext-proc).
// Empty defaults to passthrough (same as validateAndCompleteApp). Only explicit platform uses platform.
func effectiveAppAuthModeForGateway(cb *api.CustomBackendConfig) string {
	if cb == nil {
		return dataplane.AppAuthModePassthrough
	}
	mode := strings.TrimSpace(cb.AuthMode)
	if mode == "" {
		return dataplane.AppAuthModePassthrough
	}
	if strings.EqualFold(mode, dataplane.AppAuthModePassthrough) {
		return dataplane.AppAuthModePassthrough
	}
	return dataplane.AppAuthModePlatform
}

// buildHTTPRouteRulesNoRewrite 构建 HTTPRoute 规则：路径与容器监听路径一致，不使用 URL rewrite（用于 APP 自定义域名）。
func buildHTTPRouteRulesNoRewrite(
	cb *api.CustomBackendConfig,
	svcName string,
	routeKey string,
	servicePort int32,
	namespace string,
) ([]gatewayv1.HTTPRouteRule, error) {
	inferPaths := cb.GetEffectiveInferPaths()
	if len(inferPaths) == 0 {
		return nil, fmt.Errorf("no infer paths defined for custom backend")
	}

	pathMatchType := gatewayv1.PathMatchPathPrefix
	rules := make([]gatewayv1.HTTPRouteRule, 0, len(inferPaths))
	authBypassPathPrefixes := appAuthBypassPathPrefixesHeaderValue(cb)
	for _, inferPath := range inferPaths {
		rules = append(rules, createHTTPRouteRuleNoRewrite(
			inferPath,
			routeKey,
			svcName,
			servicePort,
			pathMatchType,
			namespace,
			authBypassPathPrefixes,
		))
	}
	return rules, nil
}

// createHTTPRouteRuleNoRewrite 单条规则：按 infer 路径前缀匹配并原样转发到后端。
func createHTTPRouteRuleNoRewrite(
	inferPath string,
	routeKey string,
	svcName string,
	servicePort int32,
	pathMatchType gatewayv1.PathMatchType,
	namespace string,
	authBypassPathPrefixes string,
) gatewayv1.HTTPRouteRule {
	processedPath := ReplaceGatewayPathPlaceholder(inferPath, routeKey)
	filters := appAuthBypassPathPrefixesFilter(authBypassPathPrefixes)
	filters = append(filters, appGatewayAppMetadataFilter(routeKey, false))
	return gatewayv1.HTTPRouteRule{
		Matches: []gatewayv1.HTTPRouteMatch{{
			Path: &gatewayv1.HTTPPathMatch{
				Type:  &pathMatchType,
				Value: &processedPath,
			},
		}},
		Filters: filters,
		BackendRefs: []gatewayv1.HTTPBackendRef{{
			BackendRef: gatewayv1.BackendRef{
				BackendObjectReference: gatewayv1.BackendObjectReference{
					Name:      gatewayv1.ObjectName(svcName),
					Namespace: (*gatewayv1.Namespace)(&namespace),
					Port:      (*gatewayv1.PortNumber)(&servicePort),
				},
			},
		}},
	}
}

// createHTTPRouteRuleAppNoURLRewrite 平台入口 APP 规则：匹配网关前缀 + infer 路径，不做 URL rewrite（gateway_strip_prefix=false）。
func createHTTPRouteRuleAppNoURLRewrite(
	inferPath string,
	routeKey string,
	svcName string,
	servicePort int32,
	gatewayBasePath string,
	pathMatchType gatewayv1.PathMatchType,
	namespace string,
	authBypassPathPrefixes string,
) gatewayv1.HTTPRouteRule {
	processedPath := ReplaceGatewayPathPlaceholder(inferPath, routeKey)
	gatewayPath := gatewayBasePath + processedPath

	filters := make([]gatewayv1.HTTPRouteFilter, 0, 2)
	filters = append(filters, appAuthBypassPathPrefixesFilter(authBypassPathPrefixes)...)
	filters = append(filters, appGatewayAppMetadataFilter(routeKey, false))

	return gatewayv1.HTTPRouteRule{
		Matches: []gatewayv1.HTTPRouteMatch{{
			Path: &gatewayv1.HTTPPathMatch{
				Type:  &pathMatchType,
				Value: &gatewayPath,
			},
		}},
		Filters: filters,
		BackendRefs: []gatewayv1.HTTPBackendRef{{
			BackendRef: gatewayv1.BackendRef{
				BackendObjectReference: gatewayv1.BackendObjectReference{
					Name:      gatewayv1.ObjectName(svcName),
					Namespace: (*gatewayv1.Namespace)(&namespace),
					Port:      (*gatewayv1.PortNumber)(&servicePort),
				},
			},
		}},
	}
}

// createHTTPRouteRule 创建单条 HTTPRoute 规则
func createHTTPRouteRule(
	inferPath string,
	routeKey string,
	svcName string,
	servicePort int32,
	gatewayBasePath string,
	pathMatchType gatewayv1.PathMatchType,
	namespace string,
	authBypassPathPrefixes string,
	isApp bool,
	appTaskID string,
	setAppMetadata bool,
) gatewayv1.HTTPRouteRule {
	processedPath := ReplaceGatewayPathPlaceholder(inferPath, routeKey)
	gatewayPath := gatewayBasePath + processedPath
	rewritePath := processedPath

	filters := make([]gatewayv1.HTTPRouteFilter, 0, 4)
	filters = append(filters, appAuthBypassPathPrefixesFilter(authBypassPathPrefixes)...)
	if setAppMetadata && isApp && appTaskID != "" {
		filters = append(filters, appGatewayAppMetadataFilter(appTaskID, true))
	}
	filters = append(filters, gatewayv1.HTTPRouteFilter{
		Type: gatewayv1.HTTPRouteFilterURLRewrite,
		URLRewrite: &gatewayv1.HTTPURLRewriteFilter{
			Path: &gatewayv1.HTTPPathModifier{
				Type:               gatewayv1.PrefixMatchHTTPPathModifier,
				ReplacePrefixMatch: &rewritePath,
			},
		},
	})

	return gatewayv1.HTTPRouteRule{
		Matches: []gatewayv1.HTTPRouteMatch{{
			Path: &gatewayv1.HTTPPathMatch{
				Type:  &pathMatchType,
				Value: &gatewayPath,
			},
		}},
		Filters: filters,
		BackendRefs: []gatewayv1.HTTPBackendRef{{
			BackendRef: gatewayv1.BackendRef{
				BackendObjectReference: gatewayv1.BackendObjectReference{
					Name:      gatewayv1.ObjectName(svcName),
					Namespace: (*gatewayv1.Namespace)(&namespace),
					Port:      (*gatewayv1.PortNumber)(&servicePort),
				},
			},
		}},
	}
}

func appAuthBypassPathPrefixesHeaderValue(cb *api.CustomBackendConfig) string {
	if cb == nil || len(cb.AuthBypassPathPrefixes) == 0 {
		return ""
	}
	return strings.Join(cb.AuthBypassPathPrefixes, ",")
}

func appAuthBypassPathPrefixesFilter(pathPrefixesHeaderValue string) []gatewayv1.HTTPRouteFilter {
	if pathPrefixesHeaderValue == "" {
		return nil
	}
	return []gatewayv1.HTTPRouteFilter{{
		Type: gatewayv1.HTTPRouteFilterRequestHeaderModifier,
		RequestHeaderModifier: &gatewayv1.HTTPHeaderFilter{
			Set: []gatewayv1.HTTPHeader{{
				Name:  gatewayv1.HTTPHeaderName(dataplane.AppBypassPathPrefixesHeader),
				Value: pathPrefixesHeaderValue,
			}},
		},
	}}
}

func appGatewayAppMetadataFilter(taskID string, stripPrefix bool) gatewayv1.HTTPRouteFilter {
	v := labelValueFalse
	if stripPrefix {
		v = labelValueTrue
	}
	return gatewayv1.HTTPRouteFilter{
		Type: gatewayv1.HTTPRouteFilterRequestHeaderModifier,
		RequestHeaderModifier: &gatewayv1.HTTPHeaderFilter{
			Set: []gatewayv1.HTTPHeader{
				{Name: gatewayv1.HTTPHeaderName(dataplane.AppTaskIDHeader), Value: taskID},
				{Name: gatewayv1.HTTPHeaderName(dataplane.GatewayStripPrefixHeader), Value: v},
			},
		},
	}
}

// buildCommonParams 构建通用的渲染参数
func buildCommonParams(ctx *ServingContext) (map[string]any, error) {
	if ctx.Task == nil {
		return nil, fmt.Errorf("task is nil")
	}

	// 决定使用哪个镜像和启动命令（使用缓存的配置）
	runtimeConfig := ctx.GetRuntimeConfig()

	// 获取自定义后端的端口和健康检查配置
	servicePort, readinessPath := resolveCustomBackendProbes(ctx)

	params := map[string]any{
		// 基础标识信息
		"model_id":      servedModelName(ctx.Task),
		"serv_id":       ctx.Task.ID.String(),
		"project_id":    ctx.Task.ProjectID.String(),
		"user_id":       fmt.Sprintf("%d", ctx.Task.CreatorID),
		"workload_name": workloadName(ctx),
		"runtime_name":  ctx.Task.ServingConfig.RuntimeName,
		"runtime_image": runtimeConfig.Image,
		// 任务纪元
		"task_epoch": fmt.Sprintf("%d", ctx.Task.Epoch),

		// 队列ID
		"queue_id":            ctx.Task.Resources.QueueID.String(),
		"priority_class_name": types.GetPriorityClassName(ctx.Task.Resources.Priority),

		// 自定义后端配置
		"service_port": servicePort,

		// 启动配置
		"is_launcher_mode":  runtimeConfig.IsLauncher,
		"container_command": runtimeConfig.Command,
		"container_args":    runtimeConfig.Args,
		"user_command":      runtimeConfig.UserCommand,
	}

	// APP：默认 TCP 就绪/启动探针；仅当显式配置 readiness_path 时使用 HTTP
	if api.ServingTaskType(ctx.Task.TaskType).IsApp() &&
		ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil {
		rp := strings.TrimSpace(ctx.Task.ServingConfig.CustomBackend.ReadinessPath)
		params["readiness_use_http"] = rp != ""
		if rp != "" {
			params["readiness_path"] = rp
		}
	} else {
		params["readiness_path"] = readinessPath
		params["readiness_use_http"] = true
	}

	return params, nil
}

// resolveCustomBackendProbes 获取自定义后端的端口和健康检查路径
func resolveCustomBackendProbes(ctx *ServingContext) (servicePort int32, readinessPath string) {
	// 默认值
	servicePort = DefaultServicePort
	readinessPath = DefaultHealthPath

	if ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil {
		cb := ctx.Task.ServingConfig.CustomBackend
		if cb.ServicePort > 0 {
			servicePort = cb.ServicePort
		}
		if cb.ReadinessPath != "" {
			readinessPath = cb.ReadinessPath
		}
	}
	return servicePort, readinessPath
}

func applyRunAsRootContainerSecurity(c *k8score.Container, cb *api.CustomBackendConfig) {
	if cb == nil || !cb.RunAsRoot {
		return
	}
	if c.SecurityContext == nil {
		c.SecurityContext = &k8score.SecurityContext{}
	}
	sc := c.SecurityContext

	privileged := false
	sc.Privileged = &privileged
	noEscalation := false
	sc.AllowPrivilegeEscalation = &noEscalation
	if sc.SeccompProfile == nil {
		sc.SeccompProfile = &k8score.SeccompProfile{Type: k8score.SeccompProfileTypeRuntimeDefault}
	}
	dacOverride := k8score.Capability("DAC_OVERRIDE")
	if sc.Capabilities == nil {
		sc.Capabilities = &k8score.Capabilities{
			Drop: []k8score.Capability{k8score.Capability("ALL")},
			Add:  []k8score.Capability{dacOverride},
		}
	} else if !slices.Contains(sc.Capabilities.Add, dacOverride) {
		sc.Capabilities.Add = append(sc.Capabilities.Add, dacOverride)
	}

	rootUID := int64(0)
	sc.RunAsUser = &rootUID
	runAsNonRoot := false
	sc.RunAsNonRoot = &runAsNonRoot
}

// applyCustomBackendSecurityContext 为 Serving Deployment 的 agent 容器与 Pod 注入安全上下文。
// Pod fsGroupChangePolicy 由 application/default 模板固定为 OnRootMismatch，不在代码或 common 配置中覆盖。
// - common.sharefs_group：只要 CommonCfg 非空，即同时写入容器 runAsGroup 与 Pod FSGroup（与是否 run_as_root 无关，含 0）。
// - custom_backend.run_as_root：额外写入 UID 0，并强制 privileged=false、allowPrivilegeEscalation=false、
// capabilities drop ALL、add DAC_OVERRIDE、RuntimeDefault seccomp。
func applyCustomBackendSecurityContext(ctx *ServingContext, pod *k8score.PodSpec) {
	if ctx == nil || ctx.Task == nil || pod == nil {
		return
	}
	agentIdx := -1
	for i := range pod.Containers {
		if pod.Containers[i].Name == "agent" {
			agentIdx = i
			break
		}
	}
	if agentIdx < 0 {
		return
	}
	c := &pod.Containers[agentIdx]

	if ctx.Task.ServingConfig != nil {
		applyRunAsRootContainerSecurity(c, ctx.Task.ServingConfig.CustomBackend)
	}

	if ctx.CommonCfg != nil {
		g := ctx.CommonCfg.SharefsGroup
		if c.SecurityContext == nil {
			c.SecurityContext = &k8score.SecurityContext{}
		}
		c.SecurityContext.RunAsGroup = &g
		if pod.SecurityContext == nil {
			pod.SecurityContext = &k8score.PodSecurityContext{}
		}
		pod.SecurityContext.FSGroup = &g
	}
}

// workloadName 生成 workload（Deployment 等）的名称。
// - 推理类任务：s{taskID 后 8 位} 或 s{task8}-{job8}（与历史 AIbrix/serving 一致）
// - APP：app-{task8} 或 app-{task8}-{job8}，与 ConfigMap（deploymentName-cfg）等同源前缀
func workloadName(ctx *ServingContext) string {
	if ctx == nil || ctx.Task == nil {
		return ""
	}
	return workloadResourceBaseName(ctx.Task)
}

// workloadResourceBaseName 与 workloadName 相同规则，供仅有 *ServingTaskPO 的场景使用（如 Service 命名）。
func workloadResourceBaseName(task *api.ServingTaskPO) string {
	if task == nil {
		return ""
	}
	taskIDStr := task.ID.String()
	taskIDSuffix := taskIDStr[len(taskIDStr)-8:]
	isApp := api.ServingTaskType(task.TaskType).IsApp()

	hasJob := !task.JobID.IsEmpty()
	var jobIDSuffix string
	if hasJob {
		jobIDStr := task.JobID.String()
		jobIDSuffix = jobIDStr[len(jobIDStr)-8:]
	}

	if isApp {
		if hasJob {
			return fmt.Sprintf("app-%s-%s", taskIDSuffix, jobIDSuffix)
		}
		return fmt.Sprintf("app-%s", taskIDSuffix)
	}
	if hasJob {
		return fmt.Sprintf("s%s-%s", taskIDSuffix, jobIDSuffix)
	}
	return fmt.Sprintf("s%s", taskIDSuffix)
}

// servedModelName 生成serving model的名称
func servedModelName(task *api.ServingTaskPO) string {
	if task == nil || task.ModelInfo == nil {
		return ""
	}
	return task.ModelInfo.ServedName
}

// customBackendGatewayServiceName 是 custom backend 下 Service.metadata.name 与 HTTPRoute 后端引用名。
// INFERENCE 沿用 AIbrix：与 served model 名一致；APP 与 Deployment/ConfigMap 一致，使用 app-{task8}(-{job8})。
func customBackendGatewayServiceName(task *api.ServingTaskPO) string {
	if task == nil {
		return ""
	}
	if api.ServingTaskType(task.TaskType).IsApp() {
		return workloadResourceBaseName(task)
	}
	return servedModelName(task)
}

// K8sWorkloadServiceName returns Service.metadata.name for the workload ClusterIP Service,
// matching SingleNodeBuilder.appendServiceAndRoute (BuildCustomService vs BuildService).
func K8sWorkloadServiceName(task *api.ServingTaskPO) string {
	if task == nil {
		return ""
	}
	if task.ServingConfig != nil && task.ServingConfig.IsCustomBackend() {
		return customBackendGatewayServiceName(task)
	}
	return servedModelName(task)
}

// K8sWorkloadServiceServePort returns the primary Service port for in-cluster traffic
// (custom backend business port, or DefaultServicePort for default vLLM Service).
func K8sWorkloadServiceServePort(task *api.ServingTaskPO) int32 {
	if task != nil && task.ServingConfig != nil && task.ServingConfig.IsCustomBackend() {
		servicePort, _, _ := resolveCustomBackendPorts(&ServingContext{Task: task})
		return servicePort
	}
	return DefaultServicePort
}

// K8sClusterServiceHostPort returns servicename.namespace:port for short in-cluster DNS.
// Empty namespace or empty service name yields "".
func K8sClusterServiceHostPort(task *api.ServingTaskPO, namespace string) string {
	name := K8sWorkloadServiceName(task)
	if name == "" || namespace == "" {
		return ""
	}
	port := K8sWorkloadServiceServePort(task)
	return fmt.Sprintf("%s.%s:%d", name, namespace, port)
}

// ReplaceGatewayPathPlaceholder 将路径中的 model/app 标识占位符替换为实际值
func ReplaceGatewayPathPlaceholder(path, identifier string) string {
	if path == "" {
		return path
	}
	result := path
	// 同时兼容历史 model-id 占位符与新增的 app-id 占位符
	replacements := []struct {
		placeholder string
		value       string
	}{
		{"{model-id}", identifier},
		{"{modelId}", identifier},
		{"{MODEL_ID}", identifier},
		{"{model_id}", identifier},
		{"{MODEL-ID}", identifier},
		{"{ModelId}", identifier},
		{"{app-id}", identifier},
		{"{appId}", identifier},
		{"{APP_ID}", identifier},
		{"{app_id}", identifier},
		{"{APP-ID}", identifier},
		{"{AppId}", identifier},
	}
	for _, r := range replacements {
		result = strings.ReplaceAll(result, r.placeholder, r.value)
	}
	return result
}

// generateVLLMParams 生成vLLM运行参数的base64编码
func generateVLLMParams(ctx *ServingContext) (string, error) {
	if ctx == nil || ctx.Task == nil || ctx.Task.ServingConfig == nil {
		return "", nil
	}

	sc := ctx.Task.ServingConfig
	vllmParams := sc.VllmParams
	if len(sc.RuntimeParams) > 0 {
		vllmParams = sc.RuntimeParams
	}

	// 如果没有参数，返回空字符串
	if len(vllmParams) == 0 {
		return "", nil
	}

	// 处理JSON字符串值，自动添加单引号（如果还没有）
	processedParams := make(map[string]any, len(vllmParams))
	for key, value := range vllmParams {
		if strValue, ok := value.(string); ok {
			// 检查是否是JSON字符串（以{或[开头）
			if isJSONString(strValue) && !isWrappedWithSingleQuotes(strValue) {
				processedParams[key] = "'" + strValue + "'"
			} else {
				processedParams[key] = value
			}
		} else {
			processedParams[key] = value
		}
	}

	// 将VllmParams包装在{"params": VllmParams}中
	wrappedParams := map[string]any{
		"params": processedParams,
	}

	jsonBytes, err := json.Marshal(wrappedParams)
	if err != nil {
		return "", fmt.Errorf("marshal vLLM Params failed: %w", err)
	}
	return base64.RawStdEncoding.EncodeToString(jsonBytes), nil
}

// isJSONString 检查字符串是否看起来像JSON（以{或[开头，以}或]结尾）
func isJSONString(s string) bool {
	if s == "" {
		return false
	}
	s = strings.TrimSpace(s)
	return (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"))
}

// isWrappedWithSingleQuotes 检查字符串是否已经用单引号括起来
func isWrappedWithSingleQuotes(s string) bool {
	if len(s) < 2 {
		return false
	}
	return strings.HasPrefix(s, "'") && strings.HasSuffix(s, "'")
}

// setContainerResource 设置容器的资源请求和限制
func setContainerResource(c *k8score.Container, resourceName k8score.ResourceName, value string) {
	c.Resources.Requests[resourceName] = resource.MustParse(value)
	c.Resources.Limits[resourceName] = resource.MustParse(value)
}

// addAcceleratorResources 添加加速器资源请求和限制
func addAcceleratorResources(
	c *k8score.Container,
	rtRes *commonapi.ComputingResourceSpec,
	resourceMeta *types.AcceleratorResourceMeta,
) {
	switch resourceMeta.AcceleratorVendor {
	case types.AccelVendorNvidia:
		gpuResource := k8score.ResourceName(resourceMeta.AcceleratorResourceName)
		setContainerResource(c, gpuResource, fmt.Sprintf("%d", rtRes.AcceleratorCount))

	case types.AccelVendorIluvatar:
		gpuCoreResource := k8score.ResourceName(resourceMeta.AcceleratorResourceName)

		if resourceMeta.DeviceMemUnitMiB == 0 || resourceMeta.DeviceMemResourceName == "" {
			// 没有vGPU显存配置，非vGPU模式
			setContainerResource(c, gpuCoreResource, fmt.Sprintf("%d", rtRes.AcceleratorCount))
		} else {
			// 有vGPU显存配置，设置核心和显存资源
			// iluvatar.ai/BI-V150.vCore: 100
			// iluvatar.ai/BI-V150.vMem: 128
			setContainerResource(c, gpuCoreResource, fmt.Sprintf("%d", rtRes.AcceleratorCount*100))

			gpuVMemResource := k8score.ResourceName(resourceMeta.DeviceMemResourceName)
			setContainerResource(c, gpuVMemResource,
				fmt.Sprintf("%d", rtRes.AcceleratorCount*resourceMeta.DeviceMemUnitMiB),
			)
		}
	}
}

// addRDMAResources 添加RDMA资源请求和限制
func addRDMAResources(
	c *k8score.Container,
	resourceMeta *types.AcceleratorResourceMeta,
	rdmaCfg *config.CommonRDMAConfig,
) {
	// 添加RDMA资源，资源名和单位从config中获取
	if resourceMeta.RDMASharedCount > 0 && rdmaCfg != nil && rdmaCfg.Resource != "" {
		rdmaResource := k8score.ResourceName(rdmaCfg.Resource)
		rdmaUnit := rdmaCfg.Unit
		if rdmaUnit <= 0 {
			rdmaUnit = 1 // 默认单位为1
		}
		rdmaCount := resourceMeta.RDMASharedCount * rdmaUnit
		setContainerResource(c, rdmaResource, fmt.Sprintf("%d", rdmaCount))
		// NCCL_IB_HCA 的配置， 目前无法从机型表获取，所以目前是自动探测，用户可以在UI指定env变量来配置
	}
}

// createModelStorage 创建模型存储
func createModelStorage(task *api.ServingTaskPO) (*runtime.ModelStorage, error) {
	if task.ModelInfo == nil || task.ModelInfo.Attributes == nil {
		return nil, fmt.Errorf("model info or model info attributes is nil")
	}

	// 获取存储路径
	storagePath, ok := task.ModelInfo.Attributes[AttrStoragePath]
	if !ok {
		return nil, fmt.Errorf("storage_path not found in model attributes")
	}

	// 获取挂载路径，如果没有则使用默认值
	mountPath, ok := task.ModelInfo.Attributes[AttrModelMountPath]
	if !ok {
		mountPath = DefaultModelMountPath
	}

	ms, err := runtime.NewModelStorage(task.ModelInfo.ServedName, storagePath, mountPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create model storage: %w", err)
	}
	return &ms, nil
}

// addModelStorage 添加模型存储到容器
func addModelStorage(ctx *ServingContext, c *k8score.Container) error {
	if ctx.ModelStorage == nil {
		return fmt.Errorf("model storage is nil")
	}

	// 添加 volume mount
	c.VolumeMounts = append(c.VolumeMounts, ctx.ModelStorage.GetVolumeMount())

	return nil
}

// effectiveShareDevMounts returns share_dev_mounts from custom_backend.
func effectiveShareDevMounts(ctx *ServingContext) []api.ShareDevMount {
	sc := ctx.Task.ServingConfig
	if sc == nil || sc.CustomBackend == nil {
		return nil
	}
	return sc.CustomBackend.ShareDevMounts
}

func shareDevStorageSubPath(scope, orgID, projectID string, userID int64, normSub string) (string, error) {
	var base string
	switch scope {
	case "user":
		base = path.Join(hierarchy.DEVELOPMENT, strings.TrimPrefix(
			hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopment, orgID, projectID, userID), "/"))
	case "project":
		base = path.Join(hierarchy.DEVELOPMENT, strings.TrimPrefix(
			hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopmentShare, orgID, projectID, 0), "/"))
	case "org":
		base = path.Join(hierarchy.DEVELOPMENT, strings.TrimPrefix(
			hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopmentShare, orgID, "", 0), "/"))
	default:
		return "", fmt.Errorf("invalid share_dev scope %q", scope)
	}
	if normSub == "" {
		return base, nil
	}
	return path.Join(base, normSub), nil
}

func buildAppDatasetStorageURI(
	cfg *config.CommonConfig,
	orgID, projectID string,
	userID int64,
	datasetID, versionID types.UUID,
) (string, error) {
	if cfg == nil || cfg.SharefsMethod == "" || cfg.SharefsRoot == "" {
		return "", fmt.Errorf("common config sharefs is not configured")
	}
	uidStr := fmt.Sprintf("%d", userID)
	rel := path.Join(
		dsconst.DatasetsTargetsPath,
		orgID, projectID, uidStr, datasetID.String(), versionID.String(),
	)
	return fmt.Sprintf(
		"%s://%s%s/%s",
		cfg.SharefsMethod, cfg.SharefsRoot, dsconst.PlatformAssetsRoot, rel,
	), nil
}

func appendAppStoragePair(
	cfg *config.CommonConfig,
	volName, relSubPath, containerMount string,
	readOnly bool,
) (*k8score.Volume, *k8score.VolumeMount, error) {
	if cfg == nil {
		return nil, nil, fmt.Errorf("common config is nil, cannot build app storage volume")
	}
	relSubPath = strings.TrimPrefix(relSubPath, "/")
	switch strings.ToLower(strings.TrimSpace(cfg.SharefsMethod)) {
	case "pvc":
		pvcName := getPVCName(cfg)
		vol := &k8score.Volume{
			Name: volName,
			VolumeSource: k8score.VolumeSource{
				PersistentVolumeClaim: &k8score.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}
		mount := &k8score.VolumeMount{
			Name:      volName,
			MountPath: containerMount,
			ReadOnly:  readOnly,
			SubPath:   relSubPath,
		}
		return vol, mount, nil
	default:
		hostPathType := k8score.HostPathDirectoryOrCreate
		if readOnly {
			t := k8score.HostPathDirectory
			hostPathType = t
		}
		fullHost := path.Join("/", cfg.SharefsRoot, relSubPath)
		vol := &k8score.Volume{
			Name: volName,
			VolumeSource: k8score.VolumeSource{
				HostPath: &k8score.HostPathVolumeSource{
					Path: fullHost,
					Type: &hostPathType,
				},
			},
		}
		mount := &k8score.VolumeMount{
			Name:      volName,
			MountPath: containerMount,
			ReadOnly:  readOnly,
		}
		return vol, mount, nil
	}
}

func buildAppDatasetVolumeAndMount(
	ctx *ServingContext,
	index int,
	ref api.DatasetVersionRef,
) (*k8score.Volume, *k8score.VolumeMount, error) {
	if ctx.CommonCfg == nil {
		return nil, nil, fmt.Errorf("common config is nil, cannot build dataset volume")
	}
	uri, err := buildAppDatasetStorageURI(ctx.CommonCfg,
		ctx.Task.OrganizationID.String(), ctx.Task.ProjectID.String(), ctx.Task.CreatorID, ref.ID, ref.Revision)
	if err != nil {
		return nil, nil, err
	}
	proto, claim, innerPath, err := util.ParseStorageURI(uri)
	if err != nil {
		return nil, nil, fmt.Errorf("parse dataset storage uri: %w", err)
	}
	volName := fmt.Sprintf("app-dataset-%d", index)
	containerMount := path.Join("/", hierarchy.WORKSPACE, hierarchy.JobDatasetsPath, ref.Revision.String())
	switch proto {
	case types.StorageProtocolPVC:
		vol := &k8score.Volume{
			Name: volName,
			VolumeSource: k8score.VolumeSource{
				PersistentVolumeClaim: &k8score.PersistentVolumeClaimVolumeSource{
					ClaimName: claim,
				},
			},
		}
		mount := &k8score.VolumeMount{
			Name:      volName,
			MountPath: containerMount,
			ReadOnly:  true,
			SubPath:   strings.TrimPrefix(innerPath, "/"),
		}
		return vol, mount, nil
	case types.StorageProtocolHostPath:
		hostPathType := k8score.HostPathDirectory
		vol := &k8score.Volume{
			Name: volName,
			VolumeSource: k8score.VolumeSource{
				HostPath: &k8score.HostPathVolumeSource{
					Path: innerPath,
					Type: &hostPathType,
				},
			},
		}
		mount := &k8score.VolumeMount{
			Name:      volName,
			MountPath: containerMount,
			ReadOnly:  true,
		}
		return vol, mount, nil
	default:
		return nil, nil, fmt.Errorf("unsupported dataset storage protocol %q", proto)
	}
}

// buildAppStorageVolumesAndMounts builds share_dev and dataset volumes for APP tasks.
func buildAppStorageVolumesAndMounts(ctx *ServingContext) ([]k8score.Volume, []k8score.VolumeMount, error) {
	if ctx.Task.ServingConfig == nil {
		return nil, nil, nil
	}
	sc := ctx.Task.ServingConfig
	shareList := effectiveShareDevMounts(ctx)
	nDS := 0
	for i := range sc.DatasetRefs {
		d := &sc.DatasetRefs[i]
		if !d.IsZero() {
			nDS++
		}
	}
	capacity := len(shareList) + nDS
	volumes := make([]k8score.Volume, 0, capacity)
	mounts := make([]k8score.VolumeMount, 0, capacity)

	for i, m := range shareList {
		rel, err := shareDevStorageSubPath(
			m.Scope,
			ctx.Task.OrganizationID.String(),
			ctx.Task.ProjectID.String(),
			ctx.Task.CreatorID,
			m.SubPath,
		)
		if err != nil {
			return nil, nil, err
		}
		readOnly := m.Scope != "user"
		vname := fmt.Sprintf("app-share-%d", i)
		vol, mount, err := appendAppStoragePair(ctx.CommonCfg, vname, rel, m.MountPath, readOnly)
		if err != nil {
			return nil, nil, err
		}
		volumes = append(volumes, *vol)
		mounts = append(mounts, *mount)
	}

	for i := range sc.DatasetRefs {
		ref := sc.DatasetRefs[i]
		if ref.IsZero() {
			continue
		}
		vol, mount, err := buildAppDatasetVolumeAndMount(ctx, i, ref)
		if err != nil {
			return nil, nil, err
		}
		volumes = append(volumes, *vol)
		mounts = append(mounts, *mount)
	}

	if len(volumes) == 0 {
		return nil, nil, nil
	}
	return volumes, mounts, nil
}

// getPVCName returns the PVC name from common config for shared filesystem storage.
func getPVCName(cfg *config.CommonConfig) string {
	if cfg.SharefsPVCName != "" {
		return cfg.SharefsPVCName
	}
	return "sharefs-pvc"
}

const (
	// appDefaultEphemeralStorageGiB APP 容器 ephemeral-storage request/limit 默认值（与未配置 ephemeral_storage_limit_gib 时一致）
	appDefaultEphemeralStorageGiB int64 = 1
	appMaxEphemeralStorageGiB     int64 = 10
)

// appEphemeralStorageLimitGiB 返回 APP 容器应设置的 ephemeral-storage 上限（GiB），对应 custom_backend.ephemeral_storage_limit_gib。
func appEphemeralStorageLimitGiB(task *api.ServingTaskPO) (int64, error) {
	if task == nil || task.ServingConfig == nil || task.ServingConfig.CustomBackend == nil ||
		task.ServingConfig.CustomBackend.EphemeralStorageLimitGiB <= 0 {
		return appDefaultEphemeralStorageGiB, nil
	}
	gib := int64(task.ServingConfig.CustomBackend.EphemeralStorageLimitGiB)
	if gib < 1 || gib > appMaxEphemeralStorageGiB {
		return 0, fmt.Errorf(
			"custom_backend.ephemeral_storage_limit_gib must be in [1, %d] GiB",
			appMaxEphemeralStorageGiB,
		)
	}
	return gib, nil
}

// addSharedMemoryVolume 添加共享内存到容器
func addSharedMemoryVolume(sharedMemorySize int64, pdSpec *k8score.PodSpec) error {
	if pdSpec == nil || len(pdSpec.Containers) == 0 || len(pdSpec.Volumes) == 0 {
		return fmt.Errorf("pod spec is nil or invalid volumes/containers")
	}

	emptyDir := &k8score.EmptyDirVolumeSource{
		Medium: k8score.StorageMediumMemory,
	}
	if sharedMemorySize > 0 {
		emptyDir.SizeLimit = resource.NewQuantity(
			sharedMemorySize,
			resource.BinarySI,
		)
	}

	volume := k8score.Volume{
		Name: types.SharedMemoryVolumeName,
		VolumeSource: k8score.VolumeSource{
			EmptyDir: emptyDir,
		},
	}

	volumeMount := k8score.VolumeMount{
		Name:      types.SharedMemoryVolumeName,
		MountPath: types.SharedMemoryMountPath,
	}
	// 添加共享内存到容器
	pdSpec.Volumes = append(pdSpec.Volumes, volume)
	pdSpec.Containers[0].VolumeMounts = append(pdSpec.Containers[0].VolumeMounts, volumeMount)

	return nil
}

// AddCustomAnnotations 添加自定义后端的注解
// 用户提供的 key 会自动添加前缀 "custom.bjuci.io/"
func AddCustomAnnotations(ctx *ServingContext, objectMeta *k8smeta.ObjectMeta) {
	if ctx == nil || ctx.Task == nil || ctx.Task.ServingConfig == nil {
		return
	}

	cb := ctx.Task.ServingConfig.CustomBackend
	if cb == nil || len(cb.Annotations) == 0 {
		return
	}

	if objectMeta.Annotations == nil {
		objectMeta.Annotations = make(map[string]string)
	}

	for key, value := range cb.Annotations {
		objectMeta.Annotations[CustomAnnotationPrefix+key] = value
	}
}

// GetCustomBackendServicePort 获取自定义后端的服务端口
func GetCustomBackendServicePort(ctx *ServingContext) int32 {
	if ctx.Task != nil && ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil {
		return ctx.Task.ServingConfig.CustomBackend.GetEffectiveServicePort()
	}
	return DefaultServicePort // 默认端口
}

// GetCustomBackendReadinessPath 获取自定义后端的 Readiness 路径
func GetCustomBackendReadinessPath(ctx *ServingContext) string {
	if ctx.Task != nil && ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil {
		return ctx.Task.ServingConfig.CustomBackend.GetEffectiveReadinessPath()
	}
	return DefaultHealthPath // 默认路径
}

// GetCustomBackendStartupTimeout 获取启动超时时间
func GetCustomBackendStartupTimeout(ctx *ServingContext) int32 {
	if ctx.Task != nil && ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil {
		return ctx.Task.ServingConfig.CustomBackend.GetEffectiveStartupTimeout()
	}
	return DefaultStartupTimeoutSec // 默认启动超时时间
}

// addRuntimeVolumes 从 runtime definition 的 attributes 中添加自定义 volumes
// 支持的 attribute key: "pod_volumes"
// value 格式: JSON 数组，每个元素是一个 volume 定义对象
// volume 定义格式:
//
//	{
//	  "name": "volume-name",
//	  "type": "emptyDir|hostPath|persistentVolumeClaim|configMap|secret",
//	  "mountPath": "/path/to/mount",  // 挂载路径（必需）
//	  "readOnly": false,  // 是否只读（可选，默认 false）
//	  // 根据 type 不同，需要不同的配置:
//	  // emptyDir: {"medium": "Memory|""}  // 可选，默认为空（磁盘）
//	  // hostPath: {"path": "/host/path", "type": "Directory|File|...|"}  // path 必需
//	  // persistentVolumeClaim: {"claimName": "pvc-name", "readOnly": false}  // claimName 必需
//	  // configMap: {"name": "configmap-name", "items": [...]}  // name 必需
//	  // secret: {"secretName": "secret-name", "items": [...]}  // secretName 必需
//	}
func addRuntimeVolumes(ctx *ServingContext, podSpec *k8score.PodSpec, container *k8score.Container) error {
	if ctx == nil || ctx.RuntimeSpec == nil || podSpec == nil || container == nil {
		return nil // 如果 runtime spec 为空，直接返回，不报错
	}

	// 查找 pod_volumes attribute
	var volumesAttr *runtimemanager.RuntimeAttribute
	for _, attr := range ctx.RuntimeSpec.Attributes {
		if attr.Key == "pod_volumes" {
			volumesAttr = attr
			break
		}
	}

	if volumesAttr == nil || volumesAttr.Value == nil {
		return nil // 没有定义 volumes，直接返回
	}

	// 解析 volumes 数组
	volumesArray, err := parseVolumesFromAttribute(volumesAttr.Value)
	if err != nil {
		zap.S().Warnf("failed to parse pod_volumes: %v", err)
		return err
	}
	if len(volumesArray) == 0 {
		return nil
	}

	// 解析每个 volume 定义并添加到 pod
	for _, volDef := range volumesArray {
		if err := addVolumeFromDefinition(volDef, podSpec, container); err != nil {
			zap.S().Warnf("failed to add volume: %v", err)
			// 继续处理其他 volumes，不中断整个流程
		}
	}

	return nil
}

// parseVolumesFromAttribute 从 protobuf Value 中解析 volumes 数组
func parseVolumesFromAttribute(volumesValue *structpb.Value) ([]interface{}, error) {
	if volumesValue == nil {
		return nil, nil
	}

	// 使用 AsInterface() 统一转换
	volumesInterface := volumesValue.AsInterface()
	if volumesInterface == nil {
		return nil, nil
	}

	// 根据类型处理
	switch v := volumesInterface.(type) {
	case []interface{}:
		// 已经是数组
		return v, nil
	case map[string]interface{}:
		// 单个对象，包装成数组
		return []interface{}{v}, nil
	case string:
		// JSON 字符串，尝试解析
		var volumesArray []interface{}
		if err := json.Unmarshal([]byte(v), &volumesArray); err != nil {
			return nil, fmt.Errorf("failed to parse pod_volumes as JSON array: %w", err)
		}
		return volumesArray, nil
	default:
		return nil, fmt.Errorf("unsupported pod_volumes value type: %T", volumesInterface)
	}
}

// addVolumeFromDefinition 从单个 volume 定义添加到 pod spec
func addVolumeFromDefinition(volDef interface{}, podSpec *k8score.PodSpec, container *k8score.Container) error {
	volMap, ok := volDef.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid volume definition format, expected object, got: %T", volDef)
	}

	// 获取必需字段
	name, _ := volMap["name"].(string)
	volType, _ := volMap["type"].(string)
	mountPath, _ := volMap["mountPath"].(string)

	if name == "" || volType == "" || mountPath == "" {
		return fmt.Errorf("volume definition missing required fields (name, type, mountPath): %v", volMap)
	}

	// 构建 Volume
	volume, err := buildVolumeFromAttribute(name, volType, volMap)
	if err != nil {
		return fmt.Errorf("failed to build volume %s: %w", name, err)
	}

	// 构建 VolumeMount
	readOnly, _ := volMap["readOnly"].(bool)
	volumeMount := k8score.VolumeMount{
		Name:      name,
		MountPath: mountPath,
		ReadOnly:  readOnly,
	}

	// 添加到 pod spec
	podSpec.Volumes = append(podSpec.Volumes, volume)
	container.VolumeMounts = append(container.VolumeMounts, volumeMount)

	return nil
}

// parseKeyToPathItems 从 volMap 中解析 items 字段为 KeyToPath 列表
func parseKeyToPathItems(volMap map[string]interface{}) []k8score.KeyToPath {
	items, ok := volMap["items"].([]interface{})
	if !ok {
		return nil
	}
	result := make([]k8score.KeyToPath, 0, len(items))
	for _, item := range items {
		itemMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		key, _ := itemMap["key"].(string)
		path, _ := itemMap["path"].(string)
		mode, _ := itemMap["mode"].(float64)
		if key != "" {
			keyToPath := k8score.KeyToPath{
				Key:  key,
				Path: path,
			}
			if mode > 0 {
				modeInt := int32(mode)
				keyToPath.Mode = &modeInt
			}
			result = append(result, keyToPath)
		}
	}
	return result
}

// buildVolumeFromAttribute 根据 attribute 中的定义构建 K8s Volume 对象
//
//nolint:gocyclo // 此函数需要处理多种 volume 类型，拆分会降低可读性
func buildVolumeFromAttribute(name, volType string, volMap map[string]interface{}) (k8score.Volume, error) {
	volume := k8score.Volume{
		Name: name,
	}

	switch volType {
	case "emptyDir":
		emptyDir := &k8score.EmptyDirVolumeSource{}
		if medium, ok := volMap["medium"].(string); ok && medium == "Memory" {
			emptyDir.Medium = k8score.StorageMediumMemory
		}
		volume.VolumeSource = k8score.VolumeSource{
			EmptyDir: emptyDir,
		}

	case "hostPath":
		path, ok := volMap["path"].(string)
		if !ok || path == "" {
			return volume, fmt.Errorf("hostPath volume requires 'path' field")
		}
		hostPathType := k8score.HostPathUnset
		if typeStr, ok := volMap["type"].(string); ok {
			switch typeStr {
			case "Directory":
				hostPathType = k8score.HostPathDirectory
			case "File":
				hostPathType = k8score.HostPathFile
			case "Socket":
				hostPathType = k8score.HostPathSocket
			}
		}
		volume.VolumeSource = k8score.VolumeSource{
			HostPath: &k8score.HostPathVolumeSource{
				Path: path,
				Type: &hostPathType,
			},
		}

	case "persistentVolumeClaim":
		claimName, ok := volMap["claimName"].(string)
		if !ok || claimName == "" {
			return volume, fmt.Errorf("persistentVolumeClaim volume requires 'claimName' field")
		}
		readOnly, _ := volMap["readOnly"].(bool)
		volume.VolumeSource = k8score.VolumeSource{
			PersistentVolumeClaim: &k8score.PersistentVolumeClaimVolumeSource{
				ClaimName: claimName,
				ReadOnly:  readOnly,
			},
		}

	case "configMap":
		cmName, ok := volMap["name"].(string)
		if !ok || cmName == "" {
			return volume, fmt.Errorf("configMap volume requires 'name' field")
		}
		configMap := &k8score.ConfigMapVolumeSource{
			LocalObjectReference: k8score.LocalObjectReference{
				Name: cmName,
			},
		}
		// 处理 items（可选）
		configMap.Items = parseKeyToPathItems(volMap)
		volume.VolumeSource = k8score.VolumeSource{
			ConfigMap: configMap,
		}

	case "secret":
		secretName, ok := volMap["secretName"].(string)
		if !ok || secretName == "" {
			return volume, fmt.Errorf("secret volume requires 'secretName' field")
		}
		secret := &k8score.SecretVolumeSource{
			SecretName: secretName,
		}
		// 处理 items（可选）
		secret.Items = parseKeyToPathItems(volMap)
		volume.VolumeSource = k8score.VolumeSource{
			Secret: secret,
		}

	default:
		return volume, fmt.Errorf("unsupported volume type: %s", volType)
	}

	return volume, nil
}

// addRuntimeEnv 添加运行时环境变量
func addRuntimeEnv(ctx *ServingContext, c *k8score.Container, role string) error {
	if c == nil || ctx == nil {
		return fmt.Errorf("ServingContext or Container is nil")
	}

	if c.Env == nil {
		c.Env = []k8score.EnvVar{}
	}

	addAppGatewayPublicEnvs(ctx, c)
	addUserEnvs(ctx, c)
	addCustomBackendEnv(ctx, c)
	addInferBackendEnv(ctx, c)
	addAcceleratorEnvs(ctx, c, role)
	if err := addVLLMParamsEnv(ctx, c); err != nil {
		return err
	}
	addCondaEnvs(ctx, c)

	return nil
}

// addAppGatewayPublicEnvs 为 APP 注入对外访问相关环境变量（编排时 task_id 已确定，用户可在 user_command 里引用）。
func addAppGatewayPublicEnvs(ctx *ServingContext, c *k8score.Container) {
	if ctx == nil || ctx.Task == nil || c == nil {
		return
	}
	if !api.ServingTaskType(ctx.Task.TaskType).IsApp() {
		return
	}
	pathPrefix := AppGatewayHTTPPathPrefix(ctx.Task.TaskType, ctx.Task.ID.String())
	if pathPrefix == "" {
		return
	}
	c.Env = append(c.Env, k8score.EnvVar{
		Name:  EnvAIPilotAppHTTPPathPrefix,
		Value: pathPrefix,
	})
	base := ""
	if ctx.CommonCfg != nil {
		base = strings.TrimRight(strings.TrimSpace(ctx.CommonCfg.Dataplane.Endpoint), "/")
	}
	if base != "" {
		c.Env = append(c.Env,
			k8score.EnvVar{Name: EnvAIPilotGatewayEndpoint, Value: base},
			k8score.EnvVar{Name: EnvAIPilotAppPublicBaseURL, Value: base + pathPrefix},
		)
	}
}

// addUserEnvs 添加用户环境变量
func addUserEnvs(ctx *ServingContext, c *k8score.Container) {
	if userEnvs := ctx.GetUserEnvs(); userEnvs != nil {
		for key, value := range userEnvs {
			c.Env = append(c.Env, k8score.EnvVar{
				Name:  key,
				Value: value,
			})
		}
	}
}

// addCustomBackendEnv 添加自定义后端环境变量。
func addCustomBackendEnv(ctx *ServingContext, c *k8score.Container) {
	if ctx.Task == nil || ctx.Task.ServingConfig == nil || !ctx.Task.ServingConfig.IsCustomBackend() {
		return
	}

	runtimeConfig := ctx.GetRuntimeConfig()
	if !runtimeConfig.IsLauncher {
		return
	}
	if api.ServingTaskType(ctx.Task.TaskType).IsApp() {
		return
	}

	c.Env = append(c.Env, k8score.EnvVar{
		Name:  "DL_USER_CMD",
		Value: runtimeConfig.UserCommand,
	})
	zap.S().Debugf("Set DL_USER_CMD for non-app custom backend (launcher mode): %s", runtimeConfig.UserCommand)
}

// addInferBackendEnv 添加推理后端环境变量
func addInferBackendEnv(ctx *ServingContext, c *k8score.Container) {
	runtimeBackend := "vllm"
	if ctx.Task != nil && ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.IsCustomBackend() {
		runtimeBackend = "custom"
	}
	c.Env = append(c.Env, k8score.EnvVar{
		Name:  RuntimeEnvNameInferBackend,
		Value: runtimeBackend,
	})
}

// addAcceleratorEnvs 添加加速器相关环境变量
func addAcceleratorEnvs(ctx *ServingContext, c *k8score.Container, role string) {
	if rtRes := ctx.GetComputingResourceSpec(role); rtRes != nil && rtRes.AcceleratorCount > 0 {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameInferNunProcs,
			Value: fmt.Sprintf("%d", rtRes.AcceleratorCount),
		})
	}

	if meta := ctx.GetResourceMeta(""); meta != nil {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameInferAccellerator,
			Value: meta.AcceleratorVendor,
		})
	}
}

// addVLLMParamsEnv 添加 vLLM 参数环境变量
func addVLLMParamsEnv(ctx *ServingContext, c *k8score.Container) error {
	inferParams, err := generateVLLMParams(ctx)
	if err != nil {
		zap.S().Errorf("failed to generate vLLM params: %w", err)
		return err
	}

	if inferParams != "" {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameInferParams,
			Value: inferParams,
		})
	}
	return nil
}

// addCondaEnvs 添加 Conda 相关环境变量
func addCondaEnvs(ctx *ServingContext, c *k8score.Container) {
	if ctx.RuntimeSpec == nil {
		return
	}

	if ctx.RuntimeSpec.CondaHome != "" {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameCondaHome,
			Value: ctx.RuntimeSpec.CondaHome,
		})
	}
	if ctx.RuntimeSpec.CondaEnvname != "" {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameCondaEnvName,
			Value: ctx.RuntimeSpec.CondaEnvname,
		})
	}
}

// addRuntimeResources 添加资源请求和限制
func addRuntimeResources(ctx *ServingContext, c *k8score.Container, role string) error {
	if c == nil || ctx == nil {
		return fmt.Errorf("ServingContext or Container is nil")
	}

	rtRes := ctx.GetComputingResourceSpec(role)
	if rtRes == nil {
		return fmt.Errorf("ComputingResourceSpec of role '%s' is nil", role)
	}

	// 设置基础资源请求和限制
	c.Resources = k8score.ResourceRequirements{
		Requests: k8score.ResourceList{
			k8score.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", rtRes.CpuCores*1000)),
			k8score.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", rtRes.HostMemMiB/1024)),
		},
		Limits: k8score.ResourceList{
			k8score.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", rtRes.CpuCores*1000)),
			k8score.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", rtRes.HostMemMiB/1024)),
		},
	}

	// 如果有GPU资源，添加GPU请求和限制
	if rtRes.AcceleratorCount > 0 {
		meta := ctx.GetResourceMeta("")
		if meta == nil {
			return fmt.Errorf("ResourceMeta is nil when AcceleratorCount > 0")
		}
		addAcceleratorResources(c, rtRes, meta)
		// 添加RDMA资源
		if ctx.CommonCfg != nil {
			addRDMAResources(c, meta, &ctx.CommonCfg.RDMA)
		}
	}

	// APP：限制容器可写层、emptyDir、容器日志等临时存储总量（kubelet ephemeral-storage）
	if ctx.Task != nil && api.ServingTaskType(ctx.Task.TaskType).IsApp() {
		gib, err := appEphemeralStorageLimitGiB(ctx.Task)
		if err != nil {
			return err
		}
		qty := resource.MustParse(fmt.Sprintf("%dGi", gib))
		c.Resources.Requests[k8score.ResourceEphemeralStorage] = qty
		c.Resources.Limits[k8score.ResourceEphemeralStorage] = qty
	}

	return nil
}

// applyServingConfiguredNodeAffinity 在配置启用时写入机型/静态标签类的 required 节点亲和。
func applyServingConfiguredNodeAffinity(ctx *ServingContext, podSpec *k8score.PodSpec, role string) {
	if ctx.CommonCfg == nil || !ctx.CommonCfg.NodeAffinity.Enabled {
		return
	}
	labels := make(map[string]string)
	if ctx.CommonCfg.NodeAffinity.Labels != nil {
		for key, value := range ctx.CommonCfg.NodeAffinity.Labels {
			labels[key] = value
		}
	}
	machineModel := getMachineModel(ctx, role)
	if machineModel != "" {
		labels[types.MachineModelLabel] = machineModel
	}
	if len(labels) == 0 {
		return
	}
	matchExpressions := make([]k8score.NodeSelectorRequirement, 0, len(labels))
	for key, value := range labels {
		matchExpressions = append(matchExpressions, k8score.NodeSelectorRequirement{
			Key:      key,
			Operator: k8score.NodeSelectorOpIn,
			Values:   []string{value},
		})
	}
	if podSpec.Affinity == nil {
		podSpec.Affinity = &k8score.Affinity{}
	}
	if podSpec.Affinity.NodeAffinity == nil {
		podSpec.Affinity.NodeAffinity = &k8score.NodeAffinity{}
	}
	podSpec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution = &k8score.NodeSelector{
		NodeSelectorTerms: []k8score.NodeSelectorTerm{
			{MatchExpressions: matchExpressions},
		},
	}
}

// addNodeAffinity 添加节点硬亲和性到 Pod 模板
// 如果配置启用，则添加requiredDuringSchedulingIgnoredDuringExecution规则
// 限制Pod必须调度到带有指定标签的节点上
// 如果启用了node affinity，会自动添加machine.bjuci.io/model标签，值为机型名称
//
// 无论是否写入上述机型类硬亲和，均在末尾合并 node/gpu 不可用标签硬亲和（faulttolerance.MergeUnavailableLabelHardAffinity）；
// GPU 与否由 ServingContext.RequestsAccelerator(role) 判定；并根据任务上的 EnableAutoFaultTolerance 设置或清除自动容错 label。
func addNodeAffinity(ctx *ServingContext, template *k8score.PodTemplateSpec, role string) error {
	if template == nil {
		return fmt.Errorf("pod template is nil")
	}
	podSpec := &template.Spec

	applyServingConfiguredNodeAffinity(ctx, podSpec, role)

	if podSpec.Affinity == nil {
		podSpec.Affinity = &k8score.Affinity{}
	}
	faulttolerance.MergeUnavailableLabelHardAffinity(podSpec.Affinity, ctx.RequestsAccelerator(role))
	enableFT := ctx.Task != nil && ctx.Task.EnableAutoFaultToleranceEffective()
	faulttolerance.ApplyEnableAutoFaultToleranceLabel(template, enableFT)
	return nil
}

// machineModelForNodeAffinity 用于节点亲和的机型：有加速卡时与 AcceleratorMachineModel 一致认为；
// 纯 CPU（含 APP CPU）时 ResourcePerNode.MachineModel 仍有值，需用 MachineModel() 兜底。
func machineModelForNodeAffinity(r *api.InstanceResourceDemand) string {
	if r == nil {
		return ""
	}
	if m := r.AcceleratorMachineModel(); m != "" {
		return m
	}
	return r.MachineModel()
}

// getMachineModel 根据 role 获取机型名称（单实例 / PD 的 prefill、decode；多节点 Ray 的 head、worker 共用 Resource）
func getMachineModel(ctx *ServingContext, role string) string {
	if ctx.Task == nil || ctx.Task.Resources == nil {
		return ""
	}

	// 单实例模式（含多节点 Ray：role 为 head/worker 时亦走此 Resource）
	if ctx.Task.Resources.Resource != nil {
		return machineModelForNodeAffinity(ctx.Task.Resources.Resource)
	}

	// PD分离模式
	if ctx.Task.Resources.Roleset != nil {
		if role == "prefill" && ctx.Task.Resources.Roleset.Prefill != nil {
			return machineModelForNodeAffinity(ctx.Task.Resources.Roleset.Prefill)
		}
		if role == "decode" && ctx.Task.Resources.Roleset.Decoder != nil {
			return machineModelForNodeAffinity(ctx.Task.Resources.Roleset.Decoder)
		}
	}

	return ""
}

// printObjectJSON 打印任意对象的JSON格式用于调试
func printObjectJSON(obj interface{}, objectType string) error {
	jsonBytes, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal %s to JSON: %w", objectType, err)
	}

	zap.S().Debugf("=== %s JSON Debug ===\n%s", objectType, string(jsonBytes))
	return nil
}
