// Package directorynode 目录树节点定义及相关操作
package directorynode

import (
	"path/filepath"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
)

// DirectoryNode 表示目录树节点
type DirectoryNode struct {
	Name     string           `json:"name"`
	Path     string           `json:"path"`
	Quota    int64            `json:"quota"` // 单位GiB
	Children []*DirectoryNode `json:"children,omitempty"`
}

// FindNodeByName searches for a node with the specified name in the tree rooted at the current node.
func (n *DirectoryNode) FindNodeByName(name string) *DirectoryNode {
	if n.Name == name {
		return n
	}
	for _, child := range n.Children {
		if found := child.FindNodeByName(name); found != nil {
			return found
		}
	}
	return nil
}

// ToMap converts the tree rooted at the current node into a map of name to DirectoryNode.
func (n *DirectoryNode) ToMap() map[string]*DirectoryNode {
	result := make(map[string]*DirectoryNode)
	if n == nil {
		return result
	}
	var traverse func(directoryNode *DirectoryNode)
	traverse = func(directoryNode *DirectoryNode) {
		if directoryNode == nil {
			return
		}
		var key string
		if directoryNode.Name == hierarchy.PUBLIC {
			entityID := getSecondLastDirSplit(directoryNode.Path)
			key = node.GetPublicStorageID(entityID)
		} else if userID, err := strconv.ParseInt(directoryNode.Name, 10, 64); err == nil {
			entityID := getSecondLastDirSplit(directoryNode.Path)
			key = node.GetUserStorageID(types.MustParseUUID(entityID), userID)
		} else {
			key = directoryNode.Name
		}
		result[key] = directoryNode
		for _, child := range directoryNode.Children {
			traverse(child)
		}
	}
	traverse(n)
	return result
}

// getSecondLastDirSplit returns the second last directory name from a given path.
// If the path has fewer than two directories, it returns an empty string.
func getSecondLastDirSplit(path string) string {
	// 1. 清理路径
	cleanedPath := filepath.Clean(path)
	// 2. 按分隔符分割
	parts := strings.Split(cleanedPath, string(filepath.Separator))

	// 过滤掉可能存在的空字符串（例如，绝对路径开头的空元素）
	var nonEmptyParts []string
	for _, part := range parts {
		if part != "" {
			nonEmptyParts = append(nonEmptyParts, part)
		}
	}

	// 3. 检查并返回倒数第二个元素
	if len(nonEmptyParts) < 2 {
		return ""
	}
	return nonEmptyParts[len(nonEmptyParts)-2]
}
