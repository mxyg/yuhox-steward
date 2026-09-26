# 品牌字体（随包）

- `Archivo.ttf` —— 标题字（可变字体，`wdth,wght` 两根轴）
- `SourceSans3.ttf` —— 界面正文字（可变字体，`wght` 轴）
- `IBMPlexMono-{Regular,Medium,SemiBold,Bold}.ttf` —— 读数与台账里的数字
- `LICENSE-*.txt` —— 三家家各自的 SIL OFL 1.1，随包时必须带着

## 为什么是 ttf，不是网站那套 woff2

CoreText 认不了 woff2。把 `05-网站/apps/web` 里的 woff2 拷进包里，得到的是一个
"看起来带了字体、实际静默走系统回退"的包 —— 那种包最难查。

## 从哪儿来、怎么重取

上游是 google/fonts 仓库的 `ofl/archivo`、`ofl/sourcesans3`、`ofl/ibmplexmono`。
重取（两条通道 + 回读文件头判 ttf，不看 curl 退出码）：

```bash
bash tools/build/fetch_fonts.sh
```

## 包里怎么用

`Contents/Resources/Fonts/` + `Info.plist` 的 `ATSApplicationFontsPath=Fonts`。
只对本 app 生效，不往用户系统里装字体。
真用上哪一支由壳的探针回读（`font_title=` / `font_text=` / `font_mono=`）：注册上了印
`ok:<家族名>`，没注册上印 `fallback:system` 或 `fallback:<系统塞给你的那支>`。
判据走 `open` 那一跑（LaunchServices 才是用户的路径）；回退是允许的状态，什么都不说是禁止的。
