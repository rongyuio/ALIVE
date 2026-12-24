# internal/playback

用 libmpv 播放直播流，做成 MyGo 的 `ui.VideoEngine`。这一层是薄壳：真正的播放全在 mpv 里。

bgr0 的 alpha 陷阱见下方「只干三件事」；上游 mpv 说明见
[third_party/mpv/README.md](../../third_party/mpv/README.md)。

本文件只写接口和实现约定。

## 接口

```go
type Options struct {
    Headers   []string // 回源请求头，例如 "Referer: https://live.bilibili.com/"
    Width     int      // 平台声明尺寸，仅作兜底
    Height    int
    FrameRate float64
}

func Open(ctx context.Context, upstream string, opts Options) (*Engine, error)
```

`Open` 返回时 mpv 已经收到 `loadfile`，首帧要等 `Frame` 第一次给出画面。
找不到 `libmpv-2.dll`、或 mpv 不接受这条流时返回 `ErrUnsupported`，调用方据此落到
可重试的错误终态。

`Frame(t)` 的 `changed` 来自 mpv 的渲染序号：同一帧被重复渲染不会重复通知上屏。

## 只干三件事

1. **headers** → `http-header-fields`。四个平台都校验 Referer/UA，缺了直接 403。
2. **渲染尺寸** → 按 `dwidth/dheight` 的属性事件，上限 4K。事件没到之前用平台声明值顶着。
3. **CPU 路径的 alpha** → `bgr0` 第四个字节是垃圾值（实测 0），GPU 采样不看它、CPU 光栅化
   按预乘 alpha 混合就是整块透明。所以软件帧交给 `ui/video` 之前，把每个像素的第四个
   字节写成 255。

其余（解封装、解码、缓冲、时钟、音画同步、丢帧、音频输出）全交给 mpv。**不要再往里加
调度逻辑**——上一版自研引擎就是在这里把自己卡死的。

## 库文件

`libmpv-2.dll` 是应用资源，不是「某个包的原生模块库」：

- 取件（构建前，不在运行时）：`make deps` → `tools/buildkit fetch-mpv` 从上游的
  `.7z` 里抽出它到 `resources/libmpv-2.dll`，包与 DLL 两道 sha256 钉在工具里。
  为什么不能直接在 `mygo-plugin.json` 里引一个 URL：mpv 官方不发 Windows 二进制，
  第三方构建只发整个包，而那个机制只能吃「一个文件 + sha256」。
- 定位（运行时）：`libraryPath` 只听 `mygo.App.Path(mygo.PathResources)`，文件名叫
  `libmpv-2.dll`。三种形态自然对齐：打包后资源就在 exe 旁边；`mygo dev` 把资源
  拷进 `.mygo/dev/<os>-<arch>/`；`go run` / `go test` 下 PathResources 就是仓库的
  `resources/`。

以前这里自己搜「exe 旁边 → 工作目录往上四层仓库」，还得靠一个 `ALIVE_MPV_LIB`
环境变量搞测试；那是把「资源在哪」又算了一遍的代价。

换版本改两处：`fetch_mpv.go` 里的地址与两道哈希，以及 `include/`。详见
[third_party/mpv/README.md](../../third_party/mpv/README.md)。

## 测试

```sh
make test    # 不需要先准备库：没有 DLL 时那一条自己跳过
```

`engine_path_test.go` 钉住 `libraryPath` 的唯一判据：用 `App.SetPath` 把
`PathResources` 指到临时目录，库里没有文件时错误要带「怎么补库」（`make deps`），
放上之后拿到的必须是那个路径。不靠环境变量，也不靠工作目录往上找。
要补纯逻辑测试（音频门控、CPU 采样）就写 `_test.go`，不需要网络也不需要真实流。

手动的真实流 / 基准测量不进仓库——真实流端到端（首帧、音频连续、**CPU 转换必须有内容
且 alpha 全 255**）、跨平台矩阵、同一份签名地址跑 ffmpeg 命令行（判断慢是上游还是我们）
这类脚本放 `.tmp/probes/playback/`，跑之前拷回本目录。它们要连公网或要本地推流，不进
`make check`。
