// Package local 实现本地文件系统的目录列举功能
package local

import (
	"fmt"
	"os"
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/directorynode"

	"go.uber.org/zap"
)

// ListDirectory 列举平台、组织、项目、用户四级文件目录
/**
development为根目录（平台的开发存储根目录），下面是目录结构示例：
sharefs-root/             //共享存储根目录
├─ development/           //开发存储根目录
│  ├─ public/             //平台共享目录
│  ├─ organization1/      //组织1的开发存储根目录，这里是org的uuid
│  │  ├─ public/          //组织1的共享目录
│  │  ├─ project1/        //项目1的开发存储根目录。这里是project的uuid
│  │  │  ├─ public/       //项目1的共享目录
│  │  │  ├─ user1/        //项目1下user1的目录。这里是用户的userID
│  │  │  ├─ user2/        //项目1下user2的目录
│  │  ├─ project2/        //项目2的目录
│  ├─ organization2/      //组织2的目录
*/
func (b *Local) ListDirectory() (*directorynode.DirectoryNode, error) {
	// 获取目录结构
	rootDir, err := getDirectoryStructure(b.HostRoot, 4)
	if err != nil {
		fmt.Printf("错误: %v\n", err)
		return nil, err
	}
	printDirectoryTree(rootDir, 0)
	return rootDir, nil
}

// getDirectoryStructure 获取指定深度的目录结构
func getDirectoryStructure(rootPath string, maxDepth int) (*directorynode.DirectoryNode, error) {
	// 清理路径
	absPath, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, err
	}

	// 检查路径是否存在且为目录
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s 不是一个目录", absPath)
	}

	// 创建根节点
	root := &directorynode.DirectoryNode{
		Name:  filepath.Base(absPath),
		Path:  absPath,
		Quota: -1, // local文件系统不支持配额，设置为-1
	}

	// 递归构建目录树
	err = buildTree(root, 1, maxDepth)
	if err != nil {
		return nil, err
	}

	return root, nil
}

// buildTree 递归构建目录树
func buildTree(node *directorynode.DirectoryNode, currentDepth, maxDepth int) error {
	// 如果已达到最大深度，停止递归
	if currentDepth >= maxDepth {
		return nil
	}

	// 读取目录内容
	entries, err := os.ReadDir(node.Path)
	if err != nil {
		return err
	}

	// 遍历目录项，只处理子目录
	for _, entry := range entries {
		// 忽略隐藏文件和非目录项
		if !entry.IsDir() || entry.Name()[0] == '.' {
			continue
		}
		// 创建子节点
		childPath := filepath.Join(node.Path, entry.Name())
		childNode := &directorynode.DirectoryNode{
			Name:  entry.Name(),
			Path:  childPath,
			Quota: -1, // local文件系统不支持配额，设置为-1
		}

		// 递归处理子目录
		err = buildTree(childNode, currentDepth+1, maxDepth)
		if err != nil {
			return err
		}

		// 添加到当前节点的子节点列表
		node.Children = append(node.Children, childNode)
	}

	return nil
}

// printDirectoryTree 打印目录树
func printDirectoryTree(node *directorynode.DirectoryNode, depth int) {
	// 根据深度生成缩进
	indent := ""
	for i := 0; i < depth; i++ {
		indent += "  "
	}

	// 打印当前节点
	if depth == 0 {
		zap.S().Infof("%s/\n", node.Name)
	} else {
		zap.S().Infof("%s└── %s/\n", indent, node.Name)
	}

	// 递归打印子节点
	for _, child := range node.Children {
		printDirectoryTree(child, depth+1)
	}
}
