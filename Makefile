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
	@# bootout returns before the old process is gone; bootstrap then fails with error 5
	@for i in 1 2 3 4 5 6 7 8 9 10; do launchctl print gui/$(UID)/$(LABEL) >/dev/null 2>&1 || break; sleep 0.5; done
	@for i in 1 2 3 4 5; do launchctl bootstrap gui/$(UID) $(PLIST) && exit 0; sleep 1; done; exit 1

uninstall:
	-launchctl bootout gui/$(UID)/$(LABEL) 2>/dev/null
	rm -f $(PLIST)
	rm -rf $(APP)

restart: app
	launchctl kickstart -k gui/$(UID)/$(LABEL)

log:
	tail -f $(HOME)/Library/Logs/own-utils.log
