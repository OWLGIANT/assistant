# Favicon Files

这个目录存放网站图标文件。

## 文件说明

- `favicon.svg` - 现代浏览器使用的 SVG 图标（可缩放）
- `favicon.ico` - 传统格式图标（需要额外生成）
- `favicon-192.png` - PWA 和 Android 使用（需要额外生成）
- `apple-touch-icon.png` - iOS 添加到主屏幕图标（需要额外生成）

## 生成其他格式

如果需要生成 ICO 和 PNG 格式，可以使用：

### 在线工具
- https://favicon.io/
- https://realfavicongenerator.net/

### 命令行工具
```bash
# 安装 ImageMagick
brew install imagemagick

# 从 SVG 生成 PNG
convert favicon.svg -resize 192x192 favicon-192.png
convert favicon.svg -resize 180x180 apple-touch-icon.png

# 生成 ICO
convert favicon.svg -define icon:auto-resize=32,16 favicon.ico
```

## 当前状态

✅ `favicon.svg` - 已创建（渐变紫色背景 + "AI" 白色文字）
⏳ 其他格式需要额外生成
