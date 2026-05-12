package constants

// 推荐列表 mode 常量。
const (
	RecommendModeTop     = "top"
	RecommendModeGeneral = "general"
	RecommendModeAll     = "all"
)

// IsValidRecommendMode 判断 mode 是否合法。
func IsValidRecommendMode(mode string) bool {
	return mode == RecommendModeTop || mode == RecommendModeGeneral || mode == RecommendModeAll
}
