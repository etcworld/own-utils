BIN   := $(CURDIR)/bin/own-utils
APP   := $(HOME)/Applications/OwnUtils.app
APPBIN := $(APP)/Contents/MacOS/own-utils
LABEL := com.own-utils
PLIST := $(HOME)/Library/LaunchAgents/$(LABEL).plist
UID   := $(shell id -u)
VERSION := $(shell sed -n 's/^var appVersion = "\(.*\)"/\1/p' version.go)
LDFLAGS := -X main.sourceDir=$(CURDIR)

.PHONY: build app status install uninstall restart log

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) .

app: build
	mkdir -p $(APP)/Contents/MacOS
	sed -e 's|__VERSION__|$(VERSION)|g' Info.plist.tmpl > $(APP)/Contents/Info.plist
	cp $(BIN) $(APPBIN)
	codesign --force --sign - $(APP)

status: build
	$(BIN) status

install: app
	mkdir -p $(dir $(PLIST))
	sed -e 's|__BIN__|$(APPBIN)|g' -e 's|__HOME__|$(HOME)|g' launchd.plist.tmpl > $(PLIST)
	-launchctl bootout gui/$(UID)/$(LABEL) 2>/dev/null
	launchctl bootstrap gui/$(UID) $(PLIST)

uninstall:
	-launchctl bootout gui/$(UID)/$(LABEL) 2>/dev/null
	rm -f $(PLIST)
	rm -rf $(APP)

restart: app
	launchctl kickstart -k gui/$(UID)/$(LABEL)

log:
	tail -f $(HOME)/Library/Logs/own-utils.log
