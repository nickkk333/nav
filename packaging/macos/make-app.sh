#!/bin/bash
# ============================================================
# 把 darwin 二进制打成 macOS 安装包（Nav.app + DMG）
#
# 用法：bash packaging/macos/make-app.sh <版本号> <输出目录> <二进制1> [二进制2 ...]
#   传入两个架构的二进制时用 lipo 合成通用二进制（Intel + Apple Silicon）
#
# 产出：<输出目录>/nav_<版本号>_darwin_universal.dmg
#   打开后把 Nav 拖到「应用程序」即完成安装，卸载直接删掉 App。
#
# 说明：没有 Apple 开发者证书，只能做 ad-hoc 签名，首次打开需要在访达里右键「打开」，
#       或到「系统设置 → 隐私与安全性」点「仍要打开」。
# ============================================================
set -euo pipefail

if [ "$#" -lt 3 ]; then
    echo "用法: $0 <版本号> <输出目录> <二进制1> [二进制2 ...]" >&2
    exit 1
fi

VERSION="${1#v}"
OUT_DIR="$2"
shift 2

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
APP_NAME="Nav"
BUNDLE_ID="com.nickkk333.nav"
ICON_SRC="$ROOT_DIR/desktop/icon.png"

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

APP_DIR="$STAGE/$APP_NAME.app"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"

# 可执行文件：单架构直接拷贝，多架构用 lipo 合并
if [ "$#" -gt 1 ]; then
    lipo -create "$@" -output "$APP_DIR/Contents/MacOS/nav"
else
    cp "$1" "$APP_DIR/Contents/MacOS/nav"
fi
chmod +x "$APP_DIR/Contents/MacOS/nav"

# 图标：PNG -> icns（名字必须是 iconutil 认识的固定尺寸）
ICONSET="$STAGE/icon.iconset"
mkdir -p "$ICONSET"
for size in 16 32 128 256 512; do
    sips -z "$size" "$size" "$ICON_SRC" --out "$ICONSET/icon_${size}x${size}.png" >/dev/null
    sips -z "$((size * 2))" "$((size * 2))" "$ICON_SRC" --out "$ICONSET/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP_DIR/Contents/Resources/icon.icns"

# Bundle 元数据：LSUIElement 让程序只出现在菜单栏，不占用 Dock
cat > "$APP_DIR/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key>
    <string>${APP_NAME}</string>
    <key>CFBundleDisplayName</key>
    <string>${APP_NAME}</string>
    <key>CFBundleIdentifier</key>
    <string>${BUNDLE_ID}</string>
    <key>CFBundleExecutable</key>
    <string>nav</string>
    <key>CFBundleIconFile</key>
    <string>icon</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleVersion</key>
    <string>${VERSION}</string>
    <key>CFBundleShortVersionString</key>
    <string>${VERSION}</string>
    <key>CFBundleInfoDictionaryVersion</key>
    <string>6.0</string>
    <key>LSMinimumSystemVersion</key>
    <string>11.0</string>
    <key>LSUIElement</key>
    <true/>
    <key>LSMultipleInstancesProhibited</key>
    <true/>
    <key>NSHighResolutionCapable</key>
    <true/>
</dict>
</plist>
PLIST

printf 'APPL????' > "$APP_DIR/Contents/PkgInfo"

# ad-hoc 签名：lipo 合并后原签名会失效，必须重新签
codesign --force --deep --sign - "$APP_DIR" 2>/dev/null || echo "警告：ad-hoc 签名失败，跳过"

# DMG 内容：App + 「应用程序」快捷方式 + 安装说明
DMG_STAGE="$STAGE/dmg"
mkdir -p "$DMG_STAGE"
cp -R "$APP_DIR" "$DMG_STAGE/"
ln -s /Applications "$DMG_STAGE/Applications"
cat > "$DMG_STAGE/安装说明.txt" <<'TXT'
安装：把 Nav 拖到右侧的「应用程序」文件夹。
首次打开：如果提示「无法验证开发者」，请在访达里右键 Nav → 打开，
          或到「系统设置 → 隐私与安全性」点「仍要打开」。
使用：启动后菜单栏出现 Nav 图标，右键可打开管理页面、开关开机自启动、退出。
数据：保存在 ~/Library/Application Support/Nav/data。
卸载：菜单栏退出后，把 Nav 从「应用程序」里删除即可。
TXT

mkdir -p "$OUT_DIR"
DMG_PATH="$OUT_DIR/nav_${VERSION}_darwin_universal.dmg"
rm -f "$DMG_PATH"
hdiutil create -volname "$APP_NAME" -srcfolder "$DMG_STAGE" -ov -format UDZO "$DMG_PATH" >/dev/null

echo "已生成：$DMG_PATH"
