#!/usr/bin/env bash
set -euo pipefail

# 将已编译的 macOS 桌面端二进制封装为标准 EasyPub.app（含 ad-hoc 签名与可选 zip 打包）。
#
# 用法:
#   bash scripts/package-macos-app.sh <binary_path> [out_dir] [version] [zip_output_path]

if [[ $# -lt 1 ]]; then
  echo "用法: $0 <binary_path> [out_dir] [version] [zip_output_path]" >&2
  exit 1
fi

BIN_PATH="$1"
OUT_DIR="${2:-dist}"
RAW_VERSION="${3:-0.0.0-dev}"
ZIP_OUT="${4:-}"

if [[ ! -f "${BIN_PATH}" ]]; then
  echo "错误: 未找到二进制文件 ${BIN_PATH}" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Info.plist 的短版本号不带前导 v。
BUNDLE_VERSION="${RAW_VERSION#v}"
if [[ -z "${BUNDLE_VERSION}" ]]; then
  BUNDLE_VERSION="0.0.0"
fi

APP_NAME="EasyPub"
APP_DIR="${OUT_DIR}/${APP_NAME}.app"
CONTENTS_DIR="${APP_DIR}/Contents"
MACOS_DIR="${CONTENTS_DIR}/MacOS"
RESOURCES_DIR="${CONTENTS_DIR}/Resources"

mkdir -p "${OUT_DIR}"
rm -rf "${APP_DIR:?}"
mkdir -p "${MACOS_DIR}" "${RESOURCES_DIR}"

# 复制主程序并赋予可执行权限。
cp "${BIN_PATH}" "${MACOS_DIR}/${APP_NAME}"
chmod 0755 "${MACOS_DIR}/${APP_NAME}"

# 随包附带默认阅读器字体与示例配置，桌面端首次启动只读回落并保存到用户配置目录。
if [[ -f "${REPO_ROOT}/configs/ereaders.xml" ]]; then
  cp "${REPO_ROOT}/configs/ereaders.xml" "${RESOURCES_DIR}/ereaders.xml"
fi
if [[ -f "${REPO_ROOT}/configs/config.xml" ]]; then
  cp "${REPO_ROOT}/configs/config.xml" "${RESOURCES_DIR}/config.xml"
fi

# 随包附带 macOS 桌面图标。
ICON_PLIST_ENTRY=""
if [[ -f "${REPO_ROOT}/assets/${APP_NAME}.icns" ]]; then
  cp "${REPO_ROOT}/assets/${APP_NAME}.icns" "${RESOURCES_DIR}/${APP_NAME}.icns"
  ICON_PLIST_ENTRY="  <key>CFBundleIconFile</key>
  <string>${APP_NAME}.icns</string>"
fi

# 写入标准 Apple PkgInfo 与 Info.plist。
printf 'APPL????' > "${CONTENTS_DIR}/PkgInfo"

tee "${CONTENTS_DIR}/Info.plist" > /dev/null << EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleIdentifier</key>
  <string>io.github.buglyz.easypub</string>
  <key>CFBundleVersion</key>
  <string>${BUNDLE_VERSION}</string>
  <key>CFBundleShortVersionString</key>
  <string>${BUNDLE_VERSION}</string>
  <key>CFBundleExecutable</key>
  <string>${APP_NAME}</string>
${ICON_PLIST_ENTRY}
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>NSPrincipalClass</key>
  <string>NSApplication</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSSupportsAutomaticGraphicsSwitching</key>
  <true/>
  <key>CFBundleDocumentTypes</key>
  <array>
    <dict>
      <key>CFBundleTypeName</key>
      <string>Plain Text Document</string>
      <key>CFBundleTypeRole</key>
      <string>Viewer</string>
      <key>LSHandlerRank</key>
      <string>Alternate</string>
      <key>CFBundleTypeExtensions</key>
      <array>
        <string>txt</string>
        <string>utf8</string>
        <string>gbk</string>
      </array>
      <key>CFBundleTypeMIMETypes</key>
      <array>
        <string>text/plain</string>
      </array>
    </dict>
  </array>
</dict>
</plist>
EOF

# macOS 环境下执行 ad-hoc 签名并校验（Apple Silicon 要求至少具备有效签名）。
if command -v codesign > /dev/null 2>&1; then
  codesign --force --deep --sign - "${APP_DIR}"
  codesign --verify --deep --strict "${APP_DIR}"
fi

# 如指定输出 zip 路径，则保留权限与包结构归档。
if [[ -n "${ZIP_OUT}" ]]; then
  ZIP_DIR="$(dirname "${ZIP_OUT}")"
  mkdir -p "${ZIP_DIR}"
  rm -f "${ZIP_OUT}"
  if command -v ditto > /dev/null 2>&1; then
    ditto -c -k --sequesterRsrc --keepParent "${APP_DIR}" "${ZIP_OUT}"
  else
    ZIP_ABS="$(cd "${ZIP_DIR}" && pwd)/$(basename "${ZIP_OUT}")"
    (
      cd "${OUT_DIR}"
      zip -ry "${ZIP_ABS}" "${APP_NAME}.app"
    )
  fi
  echo "==> 已打包 ${ZIP_OUT}"
else
  echo "==> 已生成 ${APP_DIR}"
fi
