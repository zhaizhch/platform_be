package i18n

import "github.com/nicksnyder/go-i18n/v2/i18n"

// Image related messages
var (
	ImageNotFound = i18n.Message{
		ID:    "image.not.found",
		Other: "image not found: {{.id}}",
	}

	ImageGetImageFailed = i18n.Message{
		ID:    "image.get.failed",
		Other: "failed to get image details: {{.err}}",
	}

	ImagePermissionDenied = i18n.Message{
		ID:    "image.permission.denied",
		Other: "permission denied to access image",
	}

	ImageOperationFailed = i18n.Message{
		ID:    "image.operation.failed",
		Other: "failed to operate image: {{.err}}",
	}

	ImageOperationTimeout = i18n.Message{
		ID:    "image.operation.timeout",
		Other: "image operation timed out",
	}

	ImageNotInActiveOrFailedState = i18n.Message{
		ID:    "image.not.active.or.failed",
		Other: "image is not in active or failed state",
	}

	ImageNotCustom = i18n.Message{
		ID:    "image.not.custom",
		Other: "image is not of custom type",
	}

	ImageLabelDeleteFailed = i18n.Message{
		ID:    "image.label.delete.failed",
		Other: "failed to delete image labels: {{.err}}",
	}

	ImageOperationCreateFailed = i18n.Message{
		ID:    "image.operation.create.failed",
		Other: "failed to create image operation: {{.err}}",
	}

	ImageStatusUpdateFailed = i18n.Message{
		ID:    "image.status.update.failed",
		Other: "failed to update image status: {{.err}}",
	}

	ImageGetFQINFailed = i18n.Message{
		ID:    "image.get.fqin.failed",
		Other: "failed to get image FQIN: {{.err}}",
	}

	ImageShareFailed = i18n.Message{
		ID:    "image.share.failed",
		Other: "failed to share image: {{.err}}",
	}

	ImageAlreadyExists = i18n.Message{
		ID:    "image.already.exists",
		Other: "image already exists: {{.name}}",
	}

	ImageGetImageListFailed = i18n.Message{
		ID:    "image.get.list.failed",
		Other: "failed to get image list: {{.err}}",
	}

	ImageShareSameOwner = i18n.Message{
		ID:    "image.share.same.owner",
		Other: "cannot share image to the same owner",
	}

	ImageShareUnsupportedTarget = i18n.Message{
		ID:    "image.share.unsupported.target",
		Other: "unsupported target owner type",
	}

	ImageHeaderRequired = i18n.Message{
		ID:    "image.header.required",
		Other: "header is required",
	}

	ImageVisibilityCheckFailed = i18n.Message{
		ID:    "image.visibility.check.failed",
		Other: "failed to check image visibility: {{.err}}",
	}

	ImageInvalidOwnerID = i18n.Message{
		ID:    "image.invalid.owner.id",
		Other: "invalid owner id",
	}

	ImageSourceImageFQINRequired = i18n.Message{
		ID:    "image.source.fqin.required",
		Other: "source image FQIN is required",
	}

	ImageSourceIDRequiredForSave = i18n.Message{
		ID:    "image.source.id.required.save",
		Other: "source ID is required for save",
	}

	ImageSourceImageIDRequiredForSave = i18n.Message{
		ID:    "image.source.image.id.required.save",
		Other: "source_image_id is required for save",
	}

	ImageTargetTypeRequired = i18n.Message{
		ID:    "image.target_type.required",
		Other: "target_type is required",
	}

	ImageInvalidTargetType = i18n.Message{
		ID:    "image.invalid.target_type",
		Other: "invalid target_type",
	}

	ImageUnsupportedScopeType = i18n.Message{
		ID:    "image.unsupported.scope.type",
		Other: "unsupported scope type",
	}

	ImageShareCannotToUser = i18n.Message{
		ID:    "image.share.cannot.to.user",
		Other: "cannot share image to user owner type",
	}

	ImageProjectOrgRequired = i18n.Message{
		ID:    "image.project.org.required",
		Other: "project ID and organization ID are required in user mode",
	}
)
