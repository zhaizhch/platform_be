package types

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateModelTaxonomy(t *testing.T) {
	t.Run("valid with usage", func(t *testing.T) {
		usage := UsageTextGeneration
		err := ValidateModelTaxonomy(ModelCategoryNLP, ModelTypeLLM, &usage)
		require.NoError(t, err)
	})

	t.Run("valid with nil usage", func(t *testing.T) {
		err := ValidateModelTaxonomy(ModelCategoryCV, ModelTypeImageDetection, nil)
		require.NoError(t, err)
	})

	t.Run("valid with category scoped other", func(t *testing.T) {
		usage := UsageFeatureExtraction
		err := ValidateModelTaxonomy(ModelCategoryMultimodal, ModelTypeMultimodalOther, &usage)
		require.NoError(t, err)
	})

	t.Run("invalid category", func(t *testing.T) {
		err := ValidateModelTaxonomy(ModelCategory("INVALID"), ModelTypeLLM, nil)
		require.Error(t, err)
	})

	t.Run("invalid type under category", func(t *testing.T) {
		err := ValidateModelTaxonomy(ModelCategoryAudio, ModelTypeLLM, nil)
		require.Error(t, err)
	})

	t.Run("invalid usage under category type", func(t *testing.T) {
		usage := UsageTextToImage
		err := ValidateModelTaxonomy(ModelCategoryNLP, ModelTypeLLM, &usage)
		require.Error(t, err)
	})
}

func TestDefaultSchemaVersionForCVSpecs(t *testing.T) {
	require.Equal(t, "1.0", DefaultSchemaVersionForCVSpecs())
}
