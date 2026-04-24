package types

import (
	"fmt"
	"sort"
)

const cvDefaultSchemaVersion = "1.0"

var categoryTypeUsage = map[ModelCategory]map[ModelType]map[Usage]struct{}{
	ModelCategoryNLP: {
		ModelTypeLLM: {
			UsageTextGeneration: {},
		},
		ModelTypeEmbedding: {
			UsageFeatureExtraction: {},
		},
		ModelTypeRerank: {
			UsageTextRanking: {},
		},
		ModelTypeNLPOther: {
			UsageFeatureExtraction:      {},
			UsageTextClassification:     {},
			UsageTokenClassification:    {},
			UsageTranslation:            {},
			UsageSummarization:          {},
			UsageQuestionAnswering:      {},
			UsageTableQuestionAnswering: {},
			UsageZeroShotClassification: {},
			UsageFillMask:               {},
			UsageSentenceSimilarity:     {},
		},
	},
	ModelCategoryMultimodal: {
		ModelTypeMLLM: {
			UsageImageTextToText: {},
		},
		ModelTypeMultimodalOther: {
			UsageFeatureExtraction: {},
		},
	},
	ModelCategoryCV: {
		ModelTypeImageGeneration: {
			UsageTextToImage:  {},
			UsageImageToImage: {},
		},
		ModelTypeImageDetection: {
			UsageObjectDetection: {},
		},
		ModelTypeImageClassification: {
			UsageImageClassification: {},
		},
		ModelTypeVideoGeneration: {
			UsageTextToVideo:  {},
			UsageImageToVideo: {},
		},
		ModelTypeVideoDetection: {
			UsageObjectDetection: {},
		},
		ModelTypeVideoClassification: {
			UsageVideoClassification: {},
		},
		ModelTypeCVOther: {
			UsageFeatureExtraction: {},
		},
	},
	ModelCategoryAudio: {
		ModelTypeTTS: {
			UsageTextToSpeech: {},
		},
		ModelTypeTextToAudio: {
			UsageTextToAudio: {},
		},
		ModelTypeASR: {
			UsageAutomaticSpeechRecognition: {},
		},
		ModelTypeAudioToAudio: {
			UsageAudioToAudio: {},
		},
		ModelTypeAudioClassification: {
			UsageAudioClassification: {},
		},
		ModelTypeVAD: {
			UsageVoiceActivityDetection: {},
		},
		ModelTypeAudioOther: {
			UsageFeatureExtraction: {},
		},
	},
	ModelCategoryOther: {
		ModelTypeMachineLearning: {
			UsageTraditionalClassification: {},
			UsageTraditionalClustering:     {},
			UsageTraditionalRegression:     {},
		},
		ModelTypeOtherOther: {
			UsageOther: {},
		},
	},
}

// ValidateModelTaxonomy validates category -> type -> usage taxonomy.
// Usage is optional: nil pointer, empty string, and unspecified value all pass.
func ValidateModelTaxonomy(category ModelCategory, modelType ModelType, usage *Usage) error {
	typeMap, ok := categoryTypeUsage[category]
	if !ok {
		return fmt.Errorf("invalid category: %s", category)
	}

	usageSet, ok := typeMap[modelType]
	if !ok {
		return fmt.Errorf("invalid type %s for category %s", modelType, category)
	}

	if usage == nil || *usage == "" || *usage == UsageUnspecified {
		return nil
	}

	if _, ok := usageSet[*usage]; !ok {
		return fmt.Errorf("invalid usage %s for category %s and type %s", *usage, category, modelType)
	}

	return nil
}

// DefaultSchemaVersionForCVSpecs returns the current normalized schema version for CV specs.
func DefaultSchemaVersionForCVSpecs() string {
	return cvDefaultSchemaVersion
}

// ModelTaxonomyTypeSnapshot is a read-only view of (type -> usages) under one category.
type ModelTaxonomyTypeSnapshot struct {
	Type   ModelType
	Usages []Usage
}

// ModelTaxonomyCategorySnapshot is a read-only view of (category -> types -> usages).
type ModelTaxonomyCategorySnapshot struct {
	Category ModelCategory
	Types    []ModelTaxonomyTypeSnapshot
}

// GetModelTaxonomySnapshot returns a stable-sorted snapshot of the current taxonomy tree.
// This is intended for front-end consumption (read-only).
func GetModelTaxonomySnapshot() []ModelTaxonomyCategorySnapshot {
	categories := make([]ModelTaxonomyCategorySnapshot, 0, len(categoryTypeUsage))

	for category, typeMap := range categoryTypeUsage {
		typeSnaps := make([]ModelTaxonomyTypeSnapshot, 0, len(typeMap))
		for modelType, usageSet := range typeMap {
			usages := make([]Usage, 0, len(usageSet))
			for u := range usageSet {
				usages = append(usages, u)
			}
			sort.Slice(usages, func(i, j int) bool { return string(usages[i]) < string(usages[j]) })
			typeSnaps = append(typeSnaps, ModelTaxonomyTypeSnapshot{
				Type:   modelType,
				Usages: usages,
			})
		}

		sort.Slice(typeSnaps, func(i, j int) bool { return string(typeSnaps[i].Type) < string(typeSnaps[j].Type) })
		categories = append(categories, ModelTaxonomyCategorySnapshot{
			Category: category,
			Types:    typeSnaps,
		})
	}

	sort.Slice(
		categories,
		func(i, j int) bool { return string(categories[i].Category) < string(categories[j].Category) },
	)
	return categories
}
