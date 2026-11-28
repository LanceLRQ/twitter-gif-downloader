# tgd

将一个视频链接下载并转成 GIF，默认使用 10 fps、240 像素宽和自适应调色板，方便在微信里发表情。

## 构建与使用

在仓库根目录构建，然后检查运行依赖。依赖缺失时，`setup` 会给出安装指引。

```sh
go build -o tgd ./cmd/tgd
./tgd setup
./tgd "https://x.com/用户/status/帖子编号" 小猫
```

把示例链接换成要下载的单个视频地址。运行 `go install ./cmd/tgd` 也可以将 `tgd` 安装到 Go 的二进制目录。

```sh
tgd "$URL"                            # 沿用下载文件名，扩展名改为 .gif
tgd --preset small "$URL" 小猫         # 8 fps，宽 160，输出小猫.gif
tgd --preset smooth "$URL" 流畅版.gif  # 15 fps，宽 480
tgd --fps 12 --width 320 "$URL" 自定义
tgd --max-size 512kb "$URL" 小图       # 512 × 1024 字节
```

选项放在 URL 前。`--width` 和 `--fps` 可单独覆盖预设。输出默认为当前目录，也可以传入带目录的文件名。同名文件会保留。转换成功后，标准输出只有 GIF 路径，提醒和错误写入标准错误。

## 大小提醒

默认提醒值为 1 MB。它用于估计微信个人表情的体积，实际发送结果以客户端为准。[大小依据与设计规格](docs/superpowers/specs/2026-11-28-tgd-cli-design.md#微信表情大小提醒)

| `--max-size` 的值 | 字节数 |
| --- | ---: |
| `1k`、`1K`、`1kb`、`1KB` | 1024 |
| `1m`、`1M`、`1mb`、`1MB` | 1048576 |
| `1000000` 或 `1000000B` | 1000000 |

仅接受正整数。文件大小等于提醒值时正常输出，超过提醒值时保留文件并提示，可换用 `--preset small` 或调低宽度、帧率后换名重试。
