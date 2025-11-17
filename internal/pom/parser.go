package pom

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// POM Maven POM文件结构
type POM struct {
	XMLName              xml.Name              `xml:"project"`
	ModelVersion         string                `xml:"modelVersion"`
	GroupID              string                `xml:"groupId"`
	ArtifactID           string                `xml:"artifactId"`
	Version              string                `xml:"version"`
	Packaging            string                `xml:"packaging"`
	Name                 string                `xml:"name"`
	Parent               *Parent               `xml:"parent"`
	Properties           Properties            `xml:"properties"`
	Dependencies         []Dependency          `xml:"dependencies>dependency"`
	DependencyManagement *DependencyManagement `xml:"dependencyManagement"`
	Modules              []string              `xml:"modules>module"`
	FilePath             string                `xml:"-"` // 文件路径，不序列化
}

// Parent 父POM信息
type Parent struct {
	GroupID      string `xml:"groupId"`
	ArtifactID   string `xml:"artifactId"`
	Version      string `xml:"version"`
	RelativePath string `xml:"relativePath"`
}

// Properties 属性定义
type Properties struct {
	Entries map[string]string `xml:"-"`
	Raw     []byte            `xml:",innerxml"`
}

// Dependency 依赖定义
type Dependency struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
	Scope      string `xml:"scope"`
	Type       string `xml:"type"`
	Optional   string `xml:"optional"`
}

// DependencyManagement 依赖管理
type DependencyManagement struct {
	Dependencies []Dependency `xml:"dependencies>dependency"`
}

// UnmarshalXML 自定义Properties解析
func (p *Properties) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	p.Entries = make(map[string]string)

	for {
		token, err := d.Token()
		if err != nil {
			break
		}

		switch t := token.(type) {
		case xml.StartElement:
			var value string
			if err := d.DecodeElement(&value, &t); err != nil {
				return err
			}
			p.Entries[t.Name.Local] = value
		case xml.EndElement:
			if t.Name == start.Name {
				return nil
			}
		}
	}
	return nil
}

// ParsePOMFile 解析单个POM文件
func ParsePOMFile(filePath string) (*POM, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败 %s: %w", filePath, err)
	}

	var pom POM
	if err := xml.Unmarshal(data, &pom); err != nil {
		return nil, fmt.Errorf("解析XML失败 %s: %w", filePath, err)
	}

	pom.FilePath = filePath

	// 如果Properties未初始化，创建空map
	if pom.Properties.Entries == nil {
		pom.Properties.Entries = make(map[string]string)
	}

	return &pom, nil
}

// ScanPOMFiles 扫描目录下所有pom.xml文件
func ScanPOMFiles(rootPath string) ([]*POM, error) {
	var poms []*POM

	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // 跳过无法访问的目录
		}

		// 跳过常见的不需要扫描的目录
		if info.IsDir() {
			name := info.Name()
			if strings.HasPrefix(name, ".") ||
				name == "target" ||
				name == "node_modules" ||
				name == "build" {
				return filepath.SkipDir
			}
			return nil
		}

		// 只处理pom.xml文件
		if info.Name() == "pom.xml" {
			pom, err := ParsePOMFile(path)
			if err != nil {
				// 记录错误但继续扫描
				fmt.Printf("警告: %v\n", err)
				return nil
			}
			poms = append(poms, pom)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return poms, nil
}

// GetFullArtifactName 获取完整的artifact名称 (groupId:artifactId)
func (d *Dependency) GetFullArtifactName() string {
	return fmt.Sprintf("%s:%s", d.GroupID, d.ArtifactID)
}

// GetDisplayName 获取显示名称
func (d *Dependency) GetDisplayName() string {
	version := d.Version
	if version == "" {
		version = "未指定"
	}
	return fmt.Sprintf("%s:%s:%s", d.GroupID, d.ArtifactID, version)
}

// ResolveVersion 解析版本号（处理属性引用如 ${spring.version}）
func (p *POM) ResolveVersion(version string) string {
	if !strings.HasPrefix(version, "${") || !strings.HasSuffix(version, "}") {
		return version
	}

	propName := version[2 : len(version)-1]
	if resolved, ok := p.Properties.Entries[propName]; ok {
		return resolved
	}

	// 返回原始引用，表示未能解析
	return version
}

// FindDependencyInManagement 在dependencyManagement中查找依赖
func (p *POM) FindDependencyInManagement(groupID, artifactID string) *Dependency {
	if p.DependencyManagement == nil {
		return nil
	}

	for i := range p.DependencyManagement.Dependencies {
		dep := &p.DependencyManagement.Dependencies[i]
		if dep.GroupID == groupID && dep.ArtifactID == artifactID {
			return dep
		}
	}

	return nil
}

// GetModuleRelativePath 获取模块相对路径
func (p *POM) GetModuleRelativePath() string {
	dir := filepath.Dir(p.FilePath)
	return filepath.Base(dir)
}

// IsParentPOM 判断是否为父POM（包含modules）
func (p *POM) IsParentPOM() bool {
	return len(p.Modules) > 0
}

// String 格式化输出POM信息
func (p *POM) String() string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("=== %s ===\n", p.FilePath))
	sb.WriteString(fmt.Sprintf("GroupID: %s\n", p.GroupID))
	sb.WriteString(fmt.Sprintf("ArtifactID: %s\n", p.ArtifactID))
	sb.WriteString(fmt.Sprintf("Version: %s\n", p.Version))

	if p.Parent != nil {
		sb.WriteString(fmt.Sprintf("Parent: %s:%s:%s\n", p.Parent.GroupID, p.Parent.ArtifactID, p.Parent.Version))
	}

	if len(p.Modules) > 0 {
		sb.WriteString(fmt.Sprintf("Modules: %v\n", p.Modules))
	}

	if len(p.Dependencies) > 0 {
		sb.WriteString(fmt.Sprintf("Dependencies: %d个\n", len(p.Dependencies)))
		for _, dep := range p.Dependencies {
			sb.WriteString(fmt.Sprintf("  - %s\n", dep.GetDisplayName()))
		}
	}

	if p.DependencyManagement != nil && len(p.DependencyManagement.Dependencies) > 0 {
		sb.WriteString(fmt.Sprintf("DependencyManagement: %d个\n", len(p.DependencyManagement.Dependencies)))
	}

	return sb.String()
}
