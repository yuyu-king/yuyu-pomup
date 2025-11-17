package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"yuyu-pomup/internal/tree"
)

// Run 启动GUI应用
func Run() {
	// 创建应用实例
	myApp := app.New()
	// 创建主窗口
	myWindow := myApp.NewWindow("YuYu PomUp - POM依赖扫描升级工具")
	myWindow.Resize(fyne.NewSize(1000, 700))

	// 创建应用实例
	appInstance := &App{
		window: myWindow,
	}

	// 构建UI
	content := appInstance.buildUI()
	myWindow.SetContent(content)

	// 显示并运行
	myWindow.ShowAndRun()
}

// App 应用实例
type App struct {
	window         fyne.Window
	pathLabel      *widget.Label
	dirTree        *widget.Tree
	depTreeText    *widget.Label
	generateBtn    *widget.Button
	searchEntry    *widget.Entry
	versionEntry   *widget.Entry
	upgradeBtn     *widget.Button
	resultLabel    *widget.Label
	selectedPath   string
	treeData       map[string][]string // 目录树数据结构
	projectTree    *tree.ProjectTree   // 依赖树数据
	searchResults  []*tree.DependencyInfo
}

// buildUI 构建用户界面
func (a *App) buildUI() *fyne.Container {
	// 顶部：目录选择区域
	a.pathLabel = widget.NewLabel("未选择目录")
	selectDirBtn := widget.NewButton("选择项目目录", a.onSelectDirectory)

	topBar := container.NewBorder(nil, nil, nil, selectDirBtn, a.pathLabel)

	// 中部左侧：目录树展示
	a.dirTree = a.createDirectoryTree()
	dirTreeContainer := container.NewBorder(
		widget.NewLabel("目录结构:"),
		nil, nil, nil,
		container.NewScroll(a.dirTree),
	)

	// 中部右侧：依赖树展示
	a.depTreeText = widget.NewLabel("点击\"生成依赖树\"按钮开始分析...")
	a.depTreeText.Wrapping = fyne.TextWrapWord
	depTreeContainer := container.NewBorder(
		widget.NewLabel("依赖树:"),
		nil, nil, nil,
		container.NewScroll(a.depTreeText),
	)

	// 生成依赖树按钮
	a.generateBtn = widget.NewButton("生成依赖树", a.onGenerateDependencyTree)
	a.generateBtn.Disable() // 初始禁用

	// 底部：搜索和升级区域
	a.searchEntry = widget.NewEntry()
	a.searchEntry.SetPlaceHolder("输入依赖名称 (如: spring-boot-starter-web)")

	a.versionEntry = widget.NewEntry()
	a.versionEntry.SetPlaceHolder("输入升级版本号 (如: 2.7.10)")

	searchBtn := widget.NewButton("搜索依赖", a.onSearchDependency)

	a.upgradeBtn = widget.NewButton("一键升级", a.onUpgradeDependency)
	a.upgradeBtn.Disable() // 初始禁用

	a.resultLabel = widget.NewLabel("")

	searchForm := container.NewVBox(
		widget.NewLabel("依赖搜索与升级:"),
		container.NewGridWithColumns(2,
			widget.NewLabel("依赖名称:"),
			a.searchEntry,
			widget.NewLabel("升级版本:"),
			a.versionEntry,
		),
		container.NewGridWithColumns(2, searchBtn, a.upgradeBtn),
		a.resultLabel,
	)

	// 主布局
	middleContent := container.NewHSplit(dirTreeContainer, depTreeContainer)
	middleContent.SetOffset(0.3) // 左侧占30%

	mainContent := container.NewBorder(
		topBar,
		container.NewVBox(a.generateBtn, searchForm),
		nil, nil,
		middleContent,
	)

	return mainContent
}

// createDirectoryTree 创建目录树组件
func (a *App) createDirectoryTree() *widget.Tree {
	a.treeData = make(map[string][]string)
	a.treeData[""] = []string{} // 根节点

	tree := widget.NewTree(
		// ChildUIDs: 返回某个节点的所有子节点
		func(uid string) []string {
			if children, ok := a.treeData[uid]; ok {
				return children
			}
			return []string{}
		},
		// IsBranch: 判断节点是否为分支（目录）
		func(uid string) bool {
			if uid == "" {
				return true
			}
			children, exists := a.treeData[uid]
			return exists && len(children) > 0
		},
		// CreateNode: 创建节点的UI
		func(branch bool) fyne.CanvasObject {
			return widget.NewLabel("")
		},
		// UpdateNode: 更新节点显示
		func(uid string, branch bool, node fyne.CanvasObject) {
			label := node.(*widget.Label)
			if uid == "" {
				label.SetText("根目录")
			} else {
				label.SetText(filepath.Base(uid))
			}
		},
	)

	return tree
}

// onSelectDirectory 选择目录事件处理
func (a *App) onSelectDirectory() {
	dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if uri == nil {
			return // 用户取消
		}

		// 获取目录路径
		path := uri.Path()
		a.selectedPath = path
		a.pathLabel.SetText(path)

		// 扫描目录结构
		a.scanDirectory(path)

		// 启用生成按钮
		a.generateBtn.Enable()
		a.resultLabel.SetText("目录已选择，可以生成依赖树")

	}, a.window)
}

// scanDirectory 扫描目录结构
func (a *App) scanDirectory(rootPath string) {
	a.treeData = make(map[string][]string)
	a.treeData[""] = []string{rootPath}

	// 递归扫描目录（限制深度避免太大）
	a.scanDirectoryRecursive(rootPath, 0, 3)

	// 刷新树显示
	a.dirTree.Refresh()
}

// scanDirectoryRecursive 递归扫描目录
func (a *App) scanDirectoryRecursive(path string, currentDepth, maxDepth int) {
	if currentDepth >= maxDepth {
		return
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}

	var children []string
	for _, entry := range entries {
		// 跳过隐藏文件和常见的无关目录
		if strings.HasPrefix(entry.Name(), ".") ||
			entry.Name() == "node_modules" ||
			entry.Name() == "target" ||
			entry.Name() == "build" {
			continue
		}

		childPath := filepath.Join(path, entry.Name())

		if entry.IsDir() {
			children = append(children, childPath)
			a.scanDirectoryRecursive(childPath, currentDepth+1, maxDepth)
		} else if entry.Name() == "pom.xml" {
			// 标记pom.xml文件
			children = append(children, childPath)
		}
	}

	a.treeData[path] = children
}

// onGenerateDependencyTree 生成依赖树
func (a *App) onGenerateDependencyTree() {
	a.resultLabel.SetText(fmt.Sprintf("正在扫描 %s 下的POM文件...", a.selectedPath))
	a.depTreeText.SetText("正在构建依赖树，请稍候...")

	// 创建并构建依赖树
	a.projectTree = tree.NewProjectTree(a.selectedPath)
	err := a.projectTree.Build()
	if err != nil {
		dialog.ShowError(err, a.window)
		a.resultLabel.SetText(fmt.Sprintf("扫描失败: %v", err))
		return
	}

	// 显示依赖树摘要
	summary := a.projectTree.GetTreeSummary()
	depList := a.projectTree.FormatDependencyList()

	displayText := summary + "\n--- 所有依赖 ---\n" + depList
	a.depTreeText.SetText(displayText)

	a.resultLabel.SetText(fmt.Sprintf("✓ 成功扫描 %d 个POM文件，发现 %d 个依赖",
		len(a.projectTree.POMs), len(a.projectTree.AllDeps)))
}

// onSearchDependency 搜索依赖
func (a *App) onSearchDependency() {
	depName := a.searchEntry.Text
	if depName == "" {
		dialog.ShowInformation("提示", "请输入依赖名称", a.window)
		return
	}

	if a.projectTree == nil {
		dialog.ShowInformation("提示", "请先生成依赖树", a.window)
		return
	}

	// 搜索依赖
	a.searchResults = a.projectTree.SearchDependency(depName)

	if len(a.searchResults) == 0 {
		a.resultLabel.SetText(fmt.Sprintf("未找到匹配 \"%s\" 的依赖", depName))
		a.depTreeText.SetText("未找到匹配的依赖")
		a.upgradeBtn.Disable()
		return
	}

	// 显示搜索结果
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("找到 %d 个匹配的依赖:\n\n", len(a.searchResults)))

	for i, dep := range a.searchResults {
		sb.WriteString(fmt.Sprintf("【%d】%s:%s\n", i+1, dep.GroupID, dep.ArtifactID))
		sb.WriteString(fmt.Sprintf("    版本: %s\n", dep.Version))
		sb.WriteString(fmt.Sprintf("    来源: %s\n", dep.Source))
		sb.WriteString(fmt.Sprintf("    声明: %s\n", dep.SourcePOM))
		if dep.Managed {
			sb.WriteString("    ✓ 通过DependencyManagement管理\n")
		}
		sb.WriteString("\n")
	}

	a.depTreeText.SetText(sb.String())
	a.resultLabel.SetText(fmt.Sprintf("✓ 找到 %d 个匹配依赖，可以输入版本号进行升级", len(a.searchResults)))
	a.upgradeBtn.Enable()
}

// onUpgradeDependency 升级依赖
func (a *App) onUpgradeDependency() {
	depName := a.searchEntry.Text
	version := a.versionEntry.Text

	if depName == "" || version == "" {
		dialog.ShowInformation("提示", "请输入依赖名称和升级版本号", a.window)
		return
	}

	// TODO: 实现依赖升级逻辑
	a.resultLabel.SetText(fmt.Sprintf("准备将 %s 升级到版本 %s", depName, version))
}
