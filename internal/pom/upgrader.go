package pom

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// UpgradeResult 升级结果
type UpgradeResult struct {
	FilePath    string
	OldVersion  string
	NewVersion  string
	Success     bool
	Message     string
	UpgradeType string // "dependencyManagement" 或 "direct"
}

// UpgradeDependencyInFile 在指定POM文件中升级依赖版本
// 策略：优先在dependencyManagement中升级，如果不存在则升级直接声明的版本
func UpgradeDependencyInFile(filePath, groupID, artifactID, newVersion string) (*UpgradeResult, error) {
	// 读取文件内容
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}

	originalContent := string(content)
	modifiedContent := originalContent
	var oldVersion string
	upgradeType := ""

	// 先尝试在dependencyManagement中查找和替换
	dmPattern := fmt.Sprintf(
		`(<dependencyManagement>[\s\S]*?<groupId>\s*%s\s*</groupId>\s*<artifactId>\s*%s\s*</artifactId>\s*<version>)([^<]+)(</version>[\s\S]*?</dependencyManagement>)`,
		regexp.QuoteMeta(groupID),
		regexp.QuoteMeta(artifactID),
	)

	dmRegex := regexp.MustCompile(dmPattern)
	if dmRegex.MatchString(originalContent) {
		matches := dmRegex.FindStringSubmatch(originalContent)
		if len(matches) >= 3 {
			oldVersion = strings.TrimSpace(matches[2])
			modifiedContent = dmRegex.ReplaceAllString(originalContent, "${1}"+newVersion+"${3}")
			upgradeType = "dependencyManagement"
		}
	}

	// 如果dependencyManagement中没找到，在dependencies中查找
	if upgradeType == "" {
		depPattern := fmt.Sprintf(
			`(<dependency>\s*<groupId>\s*%s\s*</groupId>\s*<artifactId>\s*%s\s*</artifactId>\s*<version>)([^<]+)(</version>)`,
			regexp.QuoteMeta(groupID),
			regexp.QuoteMeta(artifactID),
		)

		depRegex := regexp.MustCompile(depPattern)
		if depRegex.MatchString(originalContent) {
			matches := depRegex.FindStringSubmatch(originalContent)
			if len(matches) >= 3 {
				oldVersion = strings.TrimSpace(matches[2])
				modifiedContent = depRegex.ReplaceAllString(originalContent, "${1}"+newVersion+"${3}")
				upgradeType = "direct"
			}
		}
	}

	// 检查是否有修改
	if modifiedContent == originalContent {
		return &UpgradeResult{
			FilePath: filePath,
			Success:  false,
			Message:  fmt.Sprintf("在 %s 中未找到 %s:%s 的版本声明", filePath, groupID, artifactID),
		}, nil
	}

	// TODO(human): 实现文件写入逻辑
	// 这里需要决定是否直接写入文件，还是先备份
	// 你来决定安全策略：
	// 1. 直接覆盖原文件
	// 2. 先创建 .bak 备份文件
	// 3. 创建新文件让用户确认后手动替换

	return &UpgradeResult{
		FilePath:    filePath,
		OldVersion:  oldVersion,
		NewVersion:  newVersion,
		Success:     true,
		Message:     fmt.Sprintf("成功将版本从 %s 升级到 %s", oldVersion, newVersion),
		UpgradeType: upgradeType,
	}, nil
}

// FindAndUpgradeInAllPOMs 在所有POM文件中查找并升级依赖
func FindAndUpgradeInAllPOMs(poms []*POM, groupID, artifactID, newVersion string) ([]*UpgradeResult, error) {
	var results []*UpgradeResult

	for _, p := range poms {
		result, err := UpgradeDependencyInFile(p.FilePath, groupID, artifactID, newVersion)
		if err != nil {
			return nil, err
		}
		if result.Success {
			results = append(results, result)
		}
	}

	return results, nil
}
