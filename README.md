# vela

Go + MyGo Native UI 构建的 Git 桌面客户端，使用系统 Git CLI，采用 IntelliJ IDEA 风格工作区。

## 运行

Windows 使用 PowerShell 7，安装 Go 1.27.3 或更新版本，并确保 Git 在 PATH 中。MyGo 锁定 v0.10.0，依赖以 [go.mod](go.mod) 为准。

```powershell
go run ./cmd/vela
```

打开 Markdown 文件时，编辑器会原地显示标题、强调、列表和可勾选的任务框。光标所在行显示源码标记。右键切换 **Markdown Live Preview**，使用 **Ctrl+S** 保存原始 Markdown。

## 构建

构建工具是 MyGo 自带的 `mygo` 命令行，版本跟随 `go.mod` 锁定的 MyGo，不需要单独安装。项目配置在 [mygo.json](mygo.json)。

开发模式启动（开启 MyGo inspector）：

```powershell
go run github.com/egoist/mygo/cmd/mygo dev
```

构建正式版：

```powershell
go run github.com/egoist/mygo/cmd/mygo build
```

开发构建放在 `.mygo/`，`mygo dev` 会监视源码变化并自动重新构建。产物输出到 `dist/<平台>-<架构>/`，Windows 上是 `vela.exe` 和 `vela-setup-<版本>-amd64.exe` 安装包。正式版带 production 标志，并去掉了 inspector；Windows 版本不弹控制台窗口，所以排查启动错误请用 `go run ./cmd/vela`。用 `-o <目录>` 可以改输出目录。

## 文档

- [当前能力、待办与验证状态](docs/current.md)
- [产品与交互规范](VELA_SPEC.md)
- [技术架构与开发边界](ARCHITECTURE.md)
- [IDEA 布局参考](docs/idea-example.png)

功能代码存在不代表已经完成交互和视觉验收；实际验证状态见当前清单。

[Apache-2.0 许可证](LICENSE)
