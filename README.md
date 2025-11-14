# Go 可视对讲响铃监听

该示例在海康威视 EN-HCNetSDK V6.1.9.48 的基础上，使用 Golang + cgo 实现对可视对讲响铃事件（`COMM_ALARM_RING`）的监听。目录中只保留最小可运行所需的头文件与动态库，方便在独立项目中调用。

## 目录结构

```
go-intercom-ring/
├── go.mod
├── main.go
├── README.md
└── sdk
    ├── include
    │   └── HCNetSDK.h
    └── lib
        ├── HCNetSDK.dll / HCNetSDK.lib
        ├── HCCore.dll
        ├── hlog.dll
        ├── hpr.dll
        ├── NPQos.dll
        ├── libcrypto-1_1-x64.dll
        ├── libssl-1_1-x64.dll
        └── zlib1.dll
```

如需视频预览或语音对讲，可再按需把 `PlayCtrl.dll`、`SuperRender.dll` 等文件复制进 `sdk/lib`。

## 构建环境

1. Windows x64。
2. Go 1.21+，确保启用 cgo：`set CGO_ENABLED=1`。
3. 建议使用 Visual Studio Build Tools 或 VS 安装包，并在 **x64 Native Tools Command Prompt** 中进入目录，这样 `cl.exe`、`link.exe` 可直接被 cgo 调用；也可手动 `set CC=cl`。

## 运行示例

```powershell
cd go-intercom-ring
go run . -ip 192.168.1.20 -port 8000 -user admin -pass 12345
```

参数说明：

- `-ip`（必填）：可视对讲主机的 IP。
- `-port`：设备服务端口，默认 8000。
- `-user` / `-pass`：登录账号与密码。

程序会初始化 SDK、登录、布防并注册回调，终端实时打印 `COMM_ALARM_RING` 对应的事件；按 `Ctrl+C` 退出后会自动撤防并清理 SDK。

## 事件说明

当前随 SDK 发布的 `HCNetSDK.h` 中未直接暴露 `COMM_ALARM_RING` 宏，示例里将其视作 `COMM_ALARM_VIDEO_INTERCOM (0x1133)` 的别名。当设备只推送一般的可视对讲报警时，也会被归类到响铃事件。若后续 SDK 正式补齐宏定义，可在 `main.go` 的 cgo 头部替换成官方取值即可。

