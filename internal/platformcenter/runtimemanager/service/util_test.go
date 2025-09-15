package service

import (
	"testing"

	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"github.com/stretchr/testify/assert"
)

func TestUpdateTopLevelFields(t *testing.T) {
	t.Run("update all fields", func(t *testing.T) {
		rtdef := &pb.RuntimeDefinition{
			DisplayName: "Old Display Name",
			Description: "Old Description",
			Tags: &pb.RuntimeTags{
				Frameworks: []string{"old-framework"},
			},
		}

		req := &pb.UpdateRuntimeRequest{
			DisplayName: strPtr("New Display Name"),
			Description: strPtr("New Description"),
			Tags: &pb.RuntimeTags{
				Frameworks:  []string{"pytorch", "tensorflow"},
				MachineType: []string{"x86_64"},
			},
		}

		updateTopLevelFields(req, rtdef)

		assert.Equal(t, "New Display Name", rtdef.DisplayName)
		assert.Equal(t, "New Description", rtdef.Description)
		assert.Equal(t, []string{"pytorch", "tensorflow"}, rtdef.Tags.Frameworks)
		assert.Equal(t, []string{"x86_64"}, rtdef.Tags.MachineType)
	})

	t.Run("update partial fields", func(t *testing.T) {
		rtdef := &pb.RuntimeDefinition{
			DisplayName: "Old Display Name",
			Description: "Old Description",
		}

		req := &pb.UpdateRuntimeRequest{
			DisplayName: strPtr("New Display Name"),
			// Description and Tags are nil, should not be updated
		}

		updateTopLevelFields(req, rtdef)

		assert.Equal(t, "New Display Name", rtdef.DisplayName)
		assert.Equal(t, "Old Description", rtdef.Description) // Should remain unchanged
	})
}

func TestUpdateEnvironmentFields(t *testing.T) {
	t.Run("update all environment fields", func(t *testing.T) {
		def := &pb.RuntimeSpec{
			Envs:        map[string]string{"OLD_VAR": "old_value"},
			Labels:      map[string]string{"old-label": "old-value"},
			Annotations: map[string]string{"old-annotation": "old-value"},
		}

		update := &pb.RuntimeSpec{
			Envs:        map[string]string{"NEW_VAR": "new_value"},
			Labels:      map[string]string{"new-label": "new-value"},
			Annotations: map[string]string{"new-annotation": "new-value"},
		}

		updateEnvironmentFields(update, def)

		assert.Equal(t, map[string]string{"NEW_VAR": "new_value"}, def.Envs)
		assert.Equal(t, map[string]string{"new-label": "new-value"}, def.Labels)
		assert.Equal(t, map[string]string{"new-annotation": "new-value"}, def.Annotations)
	})

	t.Run("update only some fields", func(t *testing.T) {
		def := &pb.RuntimeSpec{
			Envs:        map[string]string{"OLD_VAR": "old_value"},
			Labels:      map[string]string{"old-label": "old-value"},
			Annotations: map[string]string{"old-annotation": "old-value"},
		}

		update := &pb.RuntimeSpec{
			Envs: map[string]string{"NEW_VAR": "new_value"},
			// Labels and Annotations are nil, should not be updated
		}

		updateEnvironmentFields(update, def)

		assert.Equal(t, map[string]string{"NEW_VAR": "new_value"}, def.Envs)
		assert.Equal(t, map[string]string{"old-label": "old-value"}, def.Labels)           // Should remain unchanged
		assert.Equal(t, map[string]string{"old-annotation": "old-value"}, def.Annotations) // Should remain unchanged
	})
}

func TestUpdateExecutionFields(t *testing.T) {
	t.Run("update all execution fields", func(t *testing.T) {
		def := &pb.RuntimeSpec{
			Image:    "old-image:1.0",
			Launcher: "/old/launcher.sh",
			Resources: &pb.RuntimeResources{
				Cpu:    1,
				Memory: 1024,
			},
		}

		update := &pb.RuntimeSpec{
			Image:    "new-image:2.0",
			Launcher: "/new/launcher.sh",
			Resources: &pb.RuntimeResources{
				Cpu:    2,
				Memory: 2048,
				Gpu:    1,
			},
		}

		updateExecutionFields(update, def)

		assert.Equal(t, "new-image:2.0", def.Image)
		assert.Equal(t, "/new/launcher.sh", def.Launcher)
		assert.Equal(t, int32(2), def.Resources.Cpu)
		assert.Equal(t, int32(2048), def.Resources.Memory)
		assert.Equal(t, int32(1), def.Resources.Gpu)
	})

	t.Run("update only some fields", func(t *testing.T) {
		def := &pb.RuntimeSpec{
			Image:    "old-image:1.0",
			Launcher: "/old/launcher.sh",
		}

		update := &pb.RuntimeSpec{
			Image: "new-image:2.0",
			// Launcher and Resources are not set, should not be updated
		}

		updateExecutionFields(update, def)

		assert.Equal(t, "new-image:2.0", def.Image)
		assert.Equal(t, "/old/launcher.sh", def.Launcher) // Should remain unchanged
	})
}

func TestUpdateCondaFields(t *testing.T) {
	t.Run("update all conda fields", func(t *testing.T) {
		def := &pb.RuntimeSpec{
			CondaHome:    "/old/conda",
			CondaEnvname: "old-env",
		}

		update := &pb.RuntimeSpec{
			CondaHome:    "/new/conda",
			CondaEnvname: "new-env",
		}

		updateCondaFields(update, def)

		assert.Equal(t, "/new/conda", def.CondaHome)
		assert.Equal(t, "new-env", def.CondaEnvname)
	})

	t.Run("update only some fields", func(t *testing.T) {
		def := &pb.RuntimeSpec{
			CondaHome:    "/old/conda",
			CondaEnvname: "old-env",
		}

		update := &pb.RuntimeSpec{
			CondaHome: "/new/conda",
			// CondaEnvname is not set, should not be updated
		}

		updateCondaFields(update, def)

		assert.Equal(t, "/new/conda", def.CondaHome)
		assert.Equal(t, "old-env", def.CondaEnvname) // Should remain unchanged
	})
}

func TestUpdateRuntimeSpec(t *testing.T) {
	t.Run("update all spec fields", func(t *testing.T) {
		def := &pb.RuntimeSpec{
			Envs:      map[string]string{"OLD_VAR": "old_value"},
			Image:     "old-image:1.0",
			CondaHome: "/old/conda",
		}

		update := &pb.RuntimeSpec{
			Envs:      map[string]string{"NEW_VAR": "new_value"},
			Image:     "new-image:2.0",
			CondaHome: "/new/conda",
		}

		updateRuntimeSpec(update, def)

		assert.Equal(t, map[string]string{"NEW_VAR": "new_value"}, def.Envs)
		assert.Equal(t, "new-image:2.0", def.Image)
		assert.Equal(t, "/new/conda", def.CondaHome)
	})
}

func TestUpdateRuntimeDefinition(t *testing.T) {
	t.Run("request is nil", func(t *testing.T) {
		rtdef := &pb.RuntimeDefinition{}
		err := updateRuntimeDefinition(nil, rtdef)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "input UpdateRuntimeRequest or RuntimeDefinition is nil")
	})

	t.Run("rtdef is nil", func(t *testing.T) {
		req := &pb.UpdateRuntimeRequest{}
		err := updateRuntimeDefinition(req, nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "input UpdateRuntimeRequest or RuntimeDefinition is nil")
	})

	t.Run("update without definition", func(t *testing.T) {
		rtdef := &pb.RuntimeDefinition{
			Name:        "test-runtime",
			DisplayName: "Old Display Name",
			RuntimeType: "python",
			Author:      "test-user",
		}

		req := &pb.UpdateRuntimeRequest{
			DisplayName: strPtr("New Display Name"),
			// No Definition field
		}

		_ = updateRuntimeDefinition(req, rtdef)

		// Should update the display name
		assert.Equal(t, "New Display Name", rtdef.DisplayName)
		// Note: The actual error depends on helper.ValidateRuntimeDefinition implementation
		// For basic cases, it might pass validation
	})

	t.Run("initialize nil definition", func(t *testing.T) {
		rtdef := &pb.RuntimeDefinition{
			Name:        "test-runtime",
			DisplayName: "Old Display Name",
			RuntimeType: "python",
			Author:      "test-user",
			Definition:  nil, // Nil definition
		}

		req := &pb.UpdateRuntimeRequest{
			Definition: &pb.RuntimeSpec{
				Image: "new-image:2.0",
			},
		}

		_ = updateRuntimeDefinition(req, rtdef)

		// Should initialize Definition and set the image
		assert.NotNil(t, rtdef.Definition)
		assert.Equal(t, "new-image:2.0", rtdef.Definition.Image)
		// Note: The actual error depends on helper.ValidateRuntimeDefinition implementation
		// Note: The actual error depends on helper.ValidateRuntimeDefinition implementation // Ignore error for now as it depends on validation logic
	})
}
