# Cross-compile dropman from WSL/Linux. Fyne needs CGO and a target C compiler.
# Windows builds use -H windowsgui so the exe opens without a console.
#   make linux
#   make windows
#   make macos

APP         := dropman
DIST        := dist
ARCH        ?= amd64
GO          ?= go
GOFLAGS     ?=
GUI_LDFLAGS := -H windowsgui
APP_ID      := com.dropman.app

MINGW_CC ?= $(shell command -v x86_64-w64-mingw32-gcc 2>/dev/null || command -v x86_64-w64-mingw64-gcc 2>/dev/null || command -v x86_64-w64-mingw32-gcc-posix 2>/dev/null || command -v x86_64-w64-mingw32-gcc-win32 2>/dev/null)
MINGW_CXX ?= $(shell command -v x86_64-w64-mingw32-g++ 2>/dev/null || command -v x86_64-w64-mingw64-g++ 2>/dev/null || command -v x86_64-w64-mingw32-g++-posix 2>/dev/null || command -v x86_64-w64-mingw32-g++-win32 2>/dev/null)
DARWIN_AMD64_CC ?= $(shell command -v o64-clang 2>/dev/null)
DARWIN_ARM64_CC ?= $(shell command -v oa64-clang 2>/dev/null)

.PHONY: linux windows macos clean help

help:
	@echo "Targets:"
	@echo "  make linux     Linux amd64 binary -> $(DIST)/linux/$(APP)"
	@echo "  make windows   Windows GUI exe -> $(DIST)/windows/$(APP).exe"
	@echo "  make macos     macOS app bundle if osxcross is installed -> $(DIST)/macos/"
	@echo "  make clean     Remove $(DIST)/"
	@echo
	@echo "Run these from WSL. Fyne cannot build with CGO_ENABLED=0."

linux:
	@command -v $(GO) >/dev/null || { echo "go not found"; exit 1; }
	@command -v gcc >/dev/null || { echo "gcc not found. In Ubuntu: sudo apt install gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev"; exit 1; }
	@if ! echo 'int main(){return 0;}' | gcc -x c - -lXxf86vm -lX11 -lXrandr -lXi -lXcursor -lXinerama -lGL -lwayland-client -lxkbcommon -o /tmp/dropman-linkcheck >/dev/null 2>&1; then \
		echo "Linux Fyne link libraries missing."; \
		echo "In Ubuntu: sudo apt install gcc pkg-config libgl1-mesa-dev xorg-dev libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev libxxf86vm-dev libwayland-dev libxkbcommon-dev"; \
		exit 1; \
	fi
	@mkdir -p $(DIST)/linux
	CGO_ENABLED=1 GOOS=linux GOARCH=$(ARCH) CC=gcc $(GO) build $(GOFLAGS) -ldflags "$(GUI_LDFLAGS)" -o $(DIST)/linux/$(APP) .
	@echo "built $(DIST)/linux/$(APP)"

windows:
	@command -v $(GO) >/dev/null || { echo "go not found"; exit 1; }
	@mkdir -p $(DIST)/windows
	@set -e; \
	mingw_cc='$(MINGW_CC)'; \
	if [ -z "$$mingw_cc" ]; then \
		mingw_cc=$$(command -v x86_64-w64-mingw32-gcc || command -v x86_64-w64-mingw64-gcc || command -v x86_64-w64-mingw32-gcc-posix || command -v x86_64-w64-mingw32-gcc-win32 || true); \
	fi; \
	if [ -z "$$mingw_cc" ]; then \
		echo "Windows cross compiler not found."; \
		echo "In Ubuntu WSL: sudo apt install gcc-mingw-w64-x86-64"; \
		exit 1; \
	fi; \
	machine=$$("$$mingw_cc" -dumpmachine); \
	case "$$machine" in \
		*mingw32*) ;; \
		*) echo "Windows CC must be MinGW, got $$mingw_cc ($$machine)"; exit 1 ;; \
	esac; \
	mingw_cxx='$(MINGW_CXX)'; \
	if [ -z "$$mingw_cxx" ]; then \
		mingw_cxx=$$(command -v x86_64-w64-mingw32-g++ || command -v x86_64-w64-mingw64-g++ || true); \
	fi; \
	if [ -z "$$mingw_cxx" ]; then mingw_cxx="$$mingw_cc"; fi; \
	echo "building windows with $$mingw_cc"; \
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="$$mingw_cc" CXX="$$mingw_cxx" CGO_LDFLAGS="-static-libgcc" \
		$(GO) build $(GOFLAGS) -ldflags "$(GUI_LDFLAGS)" -o $(DIST)/windows/$(APP).exe .; \
	echo "built $(DIST)/windows/$(APP).exe"

macos:
	@command -v $(GO) >/dev/null || { echo "go not found"; exit 1; }
	@if [ -z "$(DARWIN_AMD64_CC)" ] && [ -z "$(DARWIN_ARM64_CC)" ]; then \
		echo "macOS cross compile from WSL needs osxcross plus an Apple macOS SDK."; \
		echo "Install osxcross, accept the Xcode/SDK license, then put o64-clang and/or oa64-clang on PATH."; \
		echo "amd64 uses o64-clang. arm64 uses oa64-clang."; \
		exit 1; \
	fi
	@mkdir -p $(DIST)/macos
	@if [ -n "$(DARWIN_AMD64_CC)" ]; then \
		echo "building darwin/amd64 with $(DARWIN_AMD64_CC)"; \
		bundle="$(DIST)/macos/$(APP)-amd64.app"; \
		mkdir -p "$$bundle/Contents/MacOS"; \
		CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 CC=$(DARWIN_AMD64_CC) \
			$(GO) build $(GOFLAGS) -ldflags "$(GUI_LDFLAGS)" -o "$$bundle/Contents/MacOS/$(APP)" .; \
		$(MAKE) write-plist BUNDLE="$$bundle"; \
	fi
	@if [ -n "$(DARWIN_ARM64_CC)" ]; then \
		echo "building darwin/arm64 with $(DARWIN_ARM64_CC)"; \
		bundle="$(DIST)/macos/$(APP)-arm64.app"; \
		mkdir -p "$$bundle/Contents/MacOS"; \
		CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 CC=$(DARWIN_ARM64_CC) \
			$(GO) build $(GOFLAGS) -ldflags "$(GUI_LDFLAGS)" -o "$$bundle/Contents/MacOS/$(APP)" .; \
		$(MAKE) write-plist BUNDLE="$$bundle"; \
	fi
	@echo "built macOS app bundles in $(DIST)/macos/"

# Finder opens a raw Mach-O in Terminal. An .app bundle launches as a GUI app.
write-plist:
	@test -n "$(BUNDLE)"
	@printf '%s\n' \
		'<?xml version="1.0" encoding="UTF-8"?>' \
		'<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">' \
		'<plist version="1.0">' \
		'<dict>' \
		'  <key>CFBundleExecutable</key>' \
		'  <string>$(APP)</string>' \
		'  <key>CFBundleIdentifier</key>' \
		'  <string>$(APP_ID)</string>' \
		'  <key>CFBundleName</key>' \
		'  <string>$(APP)</string>' \
		'  <key>CFBundlePackageType</key>' \
		'  <string>APPL</string>' \
		'  <key>LSMinimumSystemVersion</key>' \
		'  <string>10.13</string>' \
		'  <key>NSHighResolutionCapable</key>' \
		'  <true/>' \
		'</dict>' \
		'</plist>' \
		> "$(BUNDLE)/Contents/Info.plist"

clean:
	rm -rf $(DIST)
