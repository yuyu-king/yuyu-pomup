package tree

import (
	"fmt"
	"path/filepath"
	"strings"
	"yuyu-pomup/internal/pom"
)

// DependencySource 依赖来源类型
type DependencySource string

const (
	SourceDirect            DependencySource = "直接声明"           // 直接在dependencies中声明
	SourceParentManagement  DependencySource = "父POM管理"          // 版本来自父POM的dependencyManagement
	SourceCurrentManagement DependencySource = "当前POM管理"         // 版本来自当前POM的dependencyManagement
	SourceTransitive        DependencySource = "传递依赖"           // 通过其他依赖传递引入
	SourceUnknown           DependencySource = "未知来源"           // 无法确定来源
)

// DependencyInfo 依赖详细信息
type DependencyInfo struct {
	GroupID    string
	ArtifactID string
	Version    string
	Scope      string
	Source     DependencySource
	SourcePOM  string // 声明此依赖的POM文件路径
	Managed    bool   // 是否通过dependencyManagement管理
}

// ProjectTree 项目依赖树
type ProjectTree struct {
	RootPath   string
	POMs       []*pom.POM
	ParentPOM  *pom.POM
	ModulePOMs []*pom.POM
	AllDeps    map[string]*DependencyInfo // key: groupId:artifactId
}

// NewProjectTree 创建新的项目树
func NewProjectTree(rootPath string) *ProjectTree {
	return &ProjectTree{
		RootPath: rootPath,
		AllDeps:  make(map[string]*DependencyInfo),
	}
}

// Build 构建依赖树
func (pt *ProjectTree) Build() error {
	// 1. 扫描所有POM文件
	poms, err := pom.ScanPOMFiles(pt.RootPath)
	if err != nil {
		return fmt.Errorf("扫描POM文件失败: %w", err)
	}

	if len(poms) == 0 {
		return fmt.Errorf("未找到pom.xml文件")
	}

	pt.POMs = poms

	// 2. 识别父POM（包含modules的POM）
	for _, p := range poms {
		if p.IsParentPOM() {
			pt.ParentPOM = p
		} else {
			pt.ModulePOMs = append(pt.ModulePOMs, p)
		}
	}

	// 如果没有显式的父POM，使用第一个POM
	if pt.ParentPOM == nil && len(poms) > 0 {
		pt.ParentPOM = poms[0]
		pt.ModulePOMs = poms[1:]
	}

	// 3. 收集所有依赖信息
	pt.collectDependencies()

	return nil
}

// collectDependencies 收集所有依赖信息
func (pt *ProjectTree) collectDependencies() {
	// 先处理父POM的dependencyManagement
	if pt.ParentPOM != nil && pt.ParentPOM.DependencyManagement != nil {
		for _, dep := range pt.ParentPOM.DependencyManagement.Dependencies {
			key := fmt.Sprintf("%s:%s", dep.GroupID, dep.ArtifactID)
			pt.AllDeps[key] = &DependencyInfo{
				GroupID:    dep.GroupID,
				ArtifactID: dep.ArtifactID,
				Version:    pt.ParentPOM.ResolveVersion(dep.Version),
				Scope:      dep.Scope,
				Source:     SourceParentManagement,
				SourcePOM:  pt.ParentPOM.FilePath,
				Managed:    true,
			}
		}
	}

	// 处理所有POM的直接依赖
	for _, p := range pt.POMs {
		// 处理当前POM的dependencyManagement
		if p.DependencyManagement != nil {
			for _, dep := range p.DependencyManagement.Dependencies {
				key := fmt.Sprintf("%s:%s", dep.GroupID, dep.ArtifactID)
				if _, exists := pt.AllDeps[key]; !exists {
					pt.AllDeps[key] = &DependencyInfo{
						GroupID:    dep.GroupID,
						ArtifactID: dep.ArtifactID,
						Version:    p.ResolveVersion(dep.Version),
						Scope:      dep.Scope,
						Source:     SourceCurrentManagement,
						SourcePOM:  p.FilePath,
						Managed:    true,
					}
				}
			}
		}

		// 处理直接依赖
		for _, dep := range p.Dependencies {
			key := fmt.Sprintf("%s:%s", dep.GroupID, dep.ArtifactID)

			version := dep.Version
			source := SourceDirect
			managed := false

			// 如果版本为空，尝试从dependencyManagement获取
			if version == "" {
				if existing, ok := pt.AllDeps[key]; ok && existing.Managed {
					version = existing.Version
					source = existing.Source
					managed = true
				} else {
					version = "未指定"
				}
			} else {
				version = p.ResolveVersion(version)
			}

			// 更新或添加依赖信息
			if existing, ok := pt.AllDeps[key]; ok {
				// 如果已存在且是管理版本，保留更详细的信息
				if !existing.Managed {
					pt.AllDeps[key] = &DependencyInfo{
						GroupID:    dep.GroupID,
						ArtifactID: dep.ArtifactID,
						Version:    version,
						Scope:      dep.Scope,
						Source:     source,
						SourcePOM:  p.FilePath,
						Managed:    managed,
					}
				}
			} else {
				pt.AllDeps[key] = &DependencyInfo{
					GroupID:    dep.GroupID,
					ArtifactID: dep.ArtifactID,
					Version:    version,
					Scope:      dep.Scope,
					Source:     source,
					SourcePOM:  p.FilePath,
					Managed:    managed,
				}
			}
		}
	}
}

// SearchDependency 搜索依赖（支持模糊匹配）
func (pt *ProjectTree) SearchDependency(keyword string) []*DependencyInfo {
	var results []*DependencyInfo
	keyword = strings.ToLower(keyword)

	for _, dep := range pt.AllDeps {
		fullName := strings.ToLower(fmt.Sprintf("%s:%s", dep.GroupID, dep.ArtifactID))
		if strings.Contains(fullName, keyword) || strings.Contains(strings.ToLower(dep.ArtifactID), keyword) {
			results = append(results, dep)
		}
	}

	return results
}

// GetDependencyDetails 获取依赖详细信息
func (pt *ProjectTree) GetDependencyDetails(groupID, artifactID string) string {
	key := fmt.Sprintf("%s:%s", groupID, artifactID)
	dep, ok := pt.AllDeps[key]
	if !ok {
		return fmt.Sprintf("未找到依赖: %s", key)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("依赖: %s:%s\n", dep.GroupID, dep.ArtifactID))
	sb.WriteString(fmt.Sprintf("当前版本: %s\n", dep.Version))
	sb.WriteString(fmt.Sprintf("版本来源: %s\n", dep.Source))
	sb.WriteString(fmt.Sprintf("声明位置: %s\n", filepath.Base(dep.SourcePOM)))
	if dep.Scope != "" {
		sb.WriteString(fmt.Sprintf("作用域: %s\n", dep.Scope))
	}
	if dep.Managed {
		sb.WriteString("✓ 通过dependencyManagement管理\n")
	}

	return sb.String()
}

// GetTreeSummary 获取依赖树摘要
func (pt *ProjectTree) GetTreeSummary() string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("项目路径: %s\n", pt.RootPath))
	sb.WriteString(fmt.Sprintf("POM文件数: %d\n", len(pt.POMs)))

	if pt.ParentPOM != nil {
		sb.WriteString(fmt.Sprintf("父POM: %s\n", filepath.Base(pt.ParentPOM.FilePath)))
		if pt.ParentPOM.DependencyManagement != nil {
			sb.WriteString(fmt.Sprintf("  - DependencyManagement: %d 个\n", len(pt.ParentPOM.DependencyManagement.Dependencies)))
		}
	}

	sb.WriteString(fmt.Sprintf("模块数: %d\n", len(pt.ModulePOMs)))
	sb.WriteString(fmt.Sprintf("总依赖数: %d\n", len(pt.AllDeps)))

	// 按来源统计
	sourceCount := make(map[DependencySource]int)
	for _, dep := range pt.AllDeps {
		sourceCount[dep.Source]++
	}

	sb.WriteString("\n依赖来源分布:\n")
	for source, count := range sourceCount {
		sb.WriteString(fmt.Sprintf("  - %s: %d\n", source, count))
	}

	return sb.String()
}

// FormatDependencyList 格式化依赖列表
func (pt *ProjectTree) FormatDependencyList() string {
	var sb strings.Builder

	for key, dep := range pt.AllDeps {
		sb.WriteString(fmt.Sprintf("%s @ %s [%s]\n", key, dep.Version, dep.Source))
	}

	return sb.String()
}
