package runtime

import (
	"fmt"
	"regexp"
	"strings"

	k8score "k8s.io/api/core/v1"
)

const (
	// ProtocolPVC is the pvc protocol.
	ProtocolPVC = "pvc"

	// ProtocolHostPath is the host path protocol.
	ProtocolHostPath = "hostpath"

	// ModelVolumeName is the name of the model volume.
	ModelVolumeName = "model"
)

// ModelStorage represents the storage configuration for serving models.
type ModelStorage struct {
	SourceName string
	Protocol   string
	PvcName    string
	PvcSubPath string
	HostPath   string
	MountPath  string // 容器内的挂载路径
}

// modelStoragePathRegexp is the regular expression for parsing the storage path.
var modelStoragePathRegexp = regexp.MustCompile(`^(?i)(pvc|hostpath)://([^:]+)(?::(.*))?$`)

// NewModelStorage creates a new ModelStorage instance from the given parameters.
func NewModelStorage(sourceName string, storagePath string, mountPath string) (ModelStorage, error) {
	ms := ModelStorage{
		SourceName: sourceName,
		MountPath:  mountPath,
	}

	if err := ms.parseStoragePath(storagePath); err != nil {
		return ms, err
	}

	return ms, nil
}

// parseStoragePath parses the storage path and sets the protocol and path components.
func (ms *ModelStorage) parseStoragePath(storagePath string) error {
	if storagePath == "" {
		return fmt.Errorf("empty model storage path")
	}

	match := modelStoragePathRegexp.FindStringSubmatch(storagePath)
	if len(match) < 4 {
		return fmt.Errorf("invalid model storage path: %s", storagePath)
	}

	protocol, pvcName, pvcSubPath := strings.ToLower(match[1]), match[2], match[3]

	ms.Protocol = protocol

	switch protocol {
	case ProtocolPVC:
		ms.PvcName = pvcName
		// 允许用户输入绝对路径或相对路径，但解析后的 subPath 必须是相对路径
		// 自动移除开头的斜杠（如果存在）
		if pvcSubPath != "" {
			ms.PvcSubPath = strings.TrimPrefix(pvcSubPath, "/")
		} else {
			ms.PvcSubPath = pvcSubPath
		}
	case ProtocolHostPath:
		ms.HostPath = pvcName
	default:
		return fmt.Errorf("unsupported protocol: %s", protocol)
	}

	return nil
}

// GetVolume 动态生成并返回 Kubernetes volume 配置
func (ms *ModelStorage) GetVolume() k8score.Volume {
	switch ms.Protocol {
	case ProtocolPVC:
		return ms.createPVCVolume()
	case ProtocolHostPath:
		return ms.createHostPathVolume()
	default:
		// 返回一个空的 volume，调用方应该检查协议是否支持
		return k8score.Volume{}
	}
}

// GetVolumeMount returns the volume mount configuration for the container.
func (ms *ModelStorage) GetVolumeMount() k8score.VolumeMount {
	return k8score.VolumeMount{
		Name:      ModelVolumeName,
		MountPath: ms.MountPath,
		SubPath:   ms.getSubPath(),
		ReadOnly:  true,
	}
}

// getSubPath returns the sub path for volume mounting.
func (ms *ModelStorage) getSubPath() string {
	switch ms.Protocol {
	case ProtocolPVC:
		return ms.PvcSubPath
	case ProtocolHostPath:
		return "" // HostPath doesn't use subPath
	default:
		return ""
	}
}

// createPVCVolume creates a PersistentVolumeClaim volume.
func (ms *ModelStorage) createPVCVolume() k8score.Volume {
	return k8score.Volume{
		Name: ModelVolumeName,
		VolumeSource: k8score.VolumeSource{
			PersistentVolumeClaim: &k8score.PersistentVolumeClaimVolumeSource{
				ClaimName: ms.PvcName,
			},
		},
	}
}

// createHostPathVolume creates a HostPath volume.
func (ms *ModelStorage) createHostPathVolume() k8score.Volume {
	hostPathType := k8score.HostPathDirectory
	return k8score.Volume{
		Name: ModelVolumeName,
		VolumeSource: k8score.VolumeSource{
			HostPath: &k8score.HostPathVolumeSource{
				Type: &hostPathType,
				Path: ms.HostPath,
			},
		},
	}
}
