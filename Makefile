.PHONY: help build test check run fake skin deb dev-ext clean

UUID := mnemo-pet@cs3306
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')

help:
	@echo "build      compile petd to ./bin/petd"
	@echo "test       vet + go tests (race detector) + python/js syntax checks"
	@echo "run        run petd from this checkout (config/state in ./data)"
	@echo "fake       a stand-in renderer that prints what petd tells the pet (needs 'make run')"
	@echo "dev-ext    symlink the extension into ~/.local/share/gnome-shell/extensions for development"
	@echo "deb        build dist/mnemo-pet_<version>_<arch>.deb"
	@echo "skin       regenerate the default skin PNGs"

build:
	cd petd && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o ../bin/petd ./cmd/petd

test: check
	cd petd && go vet ./... && go test -race -count=1 ./...

check:
	python3 -I -c "import ast,glob; [ast.parse(open(f, encoding='utf-8').read(), f) for f in glob.glob('plugins/_sdk/*.py')+glob.glob('plugins/*/main.py')+glob.glob('tools/*.py')]"
	@tmp=$$(mktemp -d) && for f in extension/*.js; do cp $$f $$tmp/$$(basename $$f .js).mjs && node --check $$tmp/$$(basename $$f .js).mjs || exit 1; done; rm -rf $$tmp

# Config and state live under ./data, so a dev run never touches ~/.local/share/mnemo-pet.
# The sockets use the normal runtime dir, so the Shell extension finds them (stop the packaged
# service first: systemctl --user stop mnemo-pet).
run: build
	mkdir -p data
	PET_DATA_DIR=./data PET_SKINS_DIR=./skins PET_PLUGINS_DIR=./plugins ./bin/petd

fake:
	python3 tools/fake_render.py

dev-ext:
	mkdir -p $(HOME)/.local/share/gnome-shell/extensions
	ln -sfn $(CURDIR)/extension $(HOME)/.local/share/gnome-shell/extensions/$(UUID)
	ln -sfn $(CURDIR)/skins $(CURDIR)/extension/skins
	@echo "linked. Start the daemon with 'make run', then: gnome-extensions enable $(UUID)"

deb:
	packaging/build-deb.sh "$(VERSION)"

skin:
	python3 tools/gen_default_skin.py

clean:
	rm -rf bin dist
