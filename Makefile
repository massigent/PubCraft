VERSION := $(shell tr -d '\r\n' < VERSION)
CORE_VERSION := $(firstword $(subst -, ,$(VERSION)))
BUILD_NUMBER := $(shell tr -d '\r\n' < BUILD_NUMBER)
PKG_VERSION := $(CORE_VERSION).$(BUILD_NUMBER)
MACOS_MIN_VERSION := 13.0
ifeq ($(shell uname -s),Darwin)
export MACOSX_DEPLOYMENT_TARGET=$(MACOS_MIN_VERSION)
endif
CC ?= cc
CFLAGS ?= -std=c11 -Wall -Wextra -O2
PREFIX ?= /usr/local
BIN := build/pubcraft
SRC := src/pubcraft.c
CLI_FRAGMENTS := $(wildcard src/cli/*.inc)
GUI := build/pubcraftgui
HOST_OS := $(shell uname -s)
GUI_TAGS :=
GUI_BUILD_ENV :=
GUI_BUILD_LDFLAGS :=
ifeq ($(HOST_OS),Linux)
GUI_TAGS := -tags webview
GUI_BUILD_ENV := CGO_ENABLED=0
endif
GUISRC := $(wildcard src/pubcraftgui/*.go) src/pubcraftgui/go.mod src/pubcraftgui/go.sum
GUIWEB := $(shell find src/pubcraftgui/web -type f)
GLAZEFORK := $(shell find third_party/glaze -type f)
FONTFILES := $(shell find fonts -type f)
THIRDPARTY := $(shell find third-party-licenses -type f)
HTML2PDF := build/pubcraft-html2pdf
CHECKCORE := build/check_core
APP := build/PubCraft.app
DMG := build/PubCraft-$(VERSION).dmg
export COPYFILE_DISABLE=1

all: check-release-version $(BIN) $(GUI) $(HTML2PDF)

check-release-version:
	python3 scripts/check_release_version.py

# Native `make all` is for development. EVERY app/release build explicitly
# rebuilds both architectures, regardless of whichever native outputs exist.
macos-universal: check-release-version
	python3 scripts/build_macos_universal.py --min-version $(MACOS_MIN_VERSION)

$(BIN): $(SRC) src/chapter_unicode_letters.h $(CLI_FRAGMENTS)
	@mkdir -p build
	$(CC) $(CFLAGS) -o $@ $<

$(GUI): $(GUISRC) $(GUIWEB) $(GLAZEFORK)
	@mkdir -p build
	$(GUI_BUILD_ENV) go -C src/pubcraftgui build $(GUI_TAGS) -trimpath -ldflags '$(GUI_BUILD_LDFLAGS)' -o ../../$(GUI) .

$(HTML2PDF): src/pubcraft-html2pdf.m
	@mkdir -p build
	@if [ "$$(uname -s)" = Darwin ]; then clang -O2 -fmodules -framework Cocoa -framework WebKit -o $@ $<; fi

install: all
	install -d $(DESTDIR)$(PREFIX)/bin $(DESTDIR)$(PREFIX)/share/man/man1 $(DESTDIR)$(PREFIX)/share/pubcraft/fonts $(DESTDIR)$(PREFIX)/share/doc/pubcraft
	install -m 755 $(BIN) $(GUI) src/pubcraft-mcp $(DESTDIR)$(PREFIX)/bin/
	cp -R fonts/. $(DESTDIR)$(PREFIX)/share/pubcraft/fonts/
	cp -R third-party-licenses $(DESTDIR)$(PREFIX)/share/doc/pubcraft/
	@if [ -f $(HTML2PDF) ]; then install -m 755 $(HTML2PDF) $(DESTDIR)$(PREFIX)/bin/; fi
	install -m 644 man/pubcraft.1 $(DESTDIR)$(PREFIX)/share/man/man1/

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/pubcraft $(DESTDIR)$(PREFIX)/bin/pubcraftgui $(DESTDIR)$(PREFIX)/bin/pubcraft-mcp $(DESTDIR)$(PREFIX)/bin/pubcraft-html2pdf $(DESTDIR)$(PREFIX)/share/man/man1/pubcraft.1

# Always assemble all resources BEFORE signing. This is ad-hoc signing only;
# Developer ID signing/notarization requires the publisher's own credentials.
app: macos-universal $(FONTFILES) $(THIRDPARTY)
	rm -rf $(APP)
	mkdir -p $(APP)/Contents/MacOS $(APP)/Contents/Resources
	cp build/pubcraft-launcher $(BIN) $(GUI) $(HTML2PDF) $(APP)/Contents/MacOS/
	cp -R fonts $(APP)/Contents/Resources/fonts
	cp -R third-party-licenses $(APP)/Contents/Resources/
	cp src/AppIcon.icns $(APP)/Contents/Resources/droplet.icns
	cp src/AppIcon.icns $(APP)/Contents/Resources/applet.icns
	python3 scripts/configure_macos_app.py $(APP) $(MACOS_MIN_VERSION)
	codesign --force --sign - $(APP)/Contents/MacOS/pubcraft-launcher
	codesign --force --sign - $(APP)/Contents/MacOS/pubcraft
	codesign --force --sign - $(APP)/Contents/MacOS/pubcraftgui
	codesign --force --sign - $(APP)/Contents/MacOS/pubcraft-html2pdf
	codesign --force --sign - $(APP)
	codesign --verify --deep --strict $(APP)
	python3 scripts/check_macos_universal.py --app $(APP)

# Unique disposable staging directories prevent stale/personal files leaking
# from a previous packaging attempt. Stop immediately on any failed command.
dmg: app
	@set -eu; stage=$$(mktemp -d /tmp/pubcraft-dmg-XXXXXX); trap 'rm -rf "$$stage"' EXIT; \
	python3 scripts/stage_macos_app.py $(APP) "$$stage/PubCraft.app"; ln -s /Applications "$$stage/Applications"; \
	cp README.md README.it.md "$$stage/"; \
	hdiutil create -volname PubCraft -srcfolder "$$stage" -ov -format UDZO $(DMG)

pkg-macos: dmg
	@set -eu; stage=$$(mktemp -d /tmp/pubcraft-mac-XXXXXX); trap 'rm -rf "$$stage"' EXIT; \
	mkdir "$$stage/portable" "$$stage/pkg"; \
	cp $(BIN) $(GUI) $(HTML2PDF) README.md README.it.md LICENSE VERSION "$$stage/portable/"; \
	cp -R fonts third-party-licenses "$$stage/portable/"; cp src/install.sh "$$stage/portable/"; \
	find "$$stage/portable" -type f -exec chmod 644 {} +; \
	chmod 755 "$$stage/portable/pubcraft" "$$stage/portable/pubcraftgui" "$$stage/portable/pubcraft-html2pdf" "$$stage/portable/install.sh"; \
	tar --uid 0 --gid 0 --uname root --gname wheel -czf build/PubCraft-$(VERSION)-macos.tar.gz -C "$$stage/portable" .; \
	python3 scripts/stage_macos_app.py $(APP) "$$stage/pkg/PubCraft.app"; \
	pkgbuild --root "$$stage/pkg" --ownership recommended --identifier com.pubcraft.app --version $(PKG_VERSION) --install-location /Applications build/PubCraft-$(VERSION).pkg; \
	ditto -c -k --keepParent "$$stage/pkg/PubCraft.app" build/PubCraft-$(VERSION)-macos-universal.app.zip
	python3 tests/check_packages.py build/PubCraft-$(VERSION)-macos.tar.gz
	python3 scripts/check_macos_universal.py --app $(APP) --app-zip build/PubCraft-$(VERSION)-macos-universal.app.zip --portable build/PubCraft-$(VERSION)-macos.tar.gz --dmg $(DMG) --pkg build/PubCraft-$(VERSION).pkg
	hdiutil verify $(DMG)

verify-macos-release:
	python3 scripts/check_macos_universal.py --app-zip build/PubCraft-$(VERSION)-macos-universal.app.zip --portable build/PubCraft-$(VERSION)-macos.tar.gz --dmg $(DMG) --pkg build/PubCraft-$(VERSION).pkg --expected-source "$$(git rev-parse HEAD)"

# Test interni del C (politica degli indici): include pubcraft.c con main
# rinominato, nessun comando pubblico aggiuntivo.
$(CHECKCORE): tests/check_core.c $(SRC) src/chapter_unicode_letters.h $(CLI_FRAGMENTS)
	@mkdir -p build
	$(CC) $(CFLAGS) -o $@ $<

check: $(BIN) $(GUI) $(CHECKCORE)
	./$(CHECKCORE)
	bash tests/test_cli.sh $(BIN)
	go -C third_party/glaze test -count=1 ./core
	go -C src/pubcraftgui test -race -count=1 -v .
	go -C src/pubcraftgui test -tags webview -race -count=1 .
	go -C src/pubcraftgui vet -tags webview ./...
	python3 -m unittest discover -s tests -p test_release_guards.py

check-browser: all
	npm --prefix tests test

verify-packages:
	python3 tests/check_packages.py

linux: linux-amd64 linux-arm64
linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go -C src/pubcraftgui build -tags webview -trimpath -o ../../build/pubcraftgui-linux-amd64 .
linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go -C src/pubcraftgui build -tags webview -trimpath -o ../../build/pubcraftgui-linux-arm64 .

# Native Linux/Windows packaging is also automated in release-build.yml.
# Linux requires dpkg-deb and checksum-verified APPIMAGETOOL/APPIMAGE_RUNTIME.
pkg-linux: linux-amd64
	@test -f build/pubcraft-linux-amd64 && python3 scripts/c_sources.py build/pubcraft-linux-amd64 || { echo 'Rebuild the native Linux C binary first.'; exit 1; }
	python3 scripts/package_release.py linux
appimage: pkg-linux

pkg-fedora: $(BIN) $(GUI)
	@test -f $(BIN) && python3 scripts/c_sources.py $(BIN) || { echo 'Rebuild the native C binary first.'; exit 1; }
	@test -f $(GUI) || { echo 'Rebuild the native GUI binary first.'; exit 1; }
	python3 scripts/package_release.py fedora

pkg-windows:
	@test -f build/pubcraft-windows-amd64.exe && python3 scripts/c_sources.py build/pubcraft-windows-amd64.exe || { echo 'Rebuild the native Windows C binary first.'; exit 1; }
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go -C src/pubcraftgui build -tags webview -trimpath -ldflags '-H=windowsgui' -o ../../build/pubcraftgui-windows-amd64.exe .
	python3 scripts/package_release.py windows

dist: pkg-macos pkg-linux pkg-windows
clean:
	rm -rf build

.PHONY: all check-release-version macos-universal verify-macos-release install uninstall app dmg pkg-macos check check-browser verify-packages linux linux-amd64 linux-arm64 pkg-linux appimage pkg-fedora pkg-windows dist clean
