SFOS_VERSION ?= 5.1.0.11
SFOS_ARCH ?= aarch64
SFOSBUILD ?= sfosbuild
DEVICE ?= 192.168.1.146
DEPLOY_USER ?= root
DEPLOY_HOST ?= $(DEPLOY_USER)@$(DEVICE)

.PHONY: all rpm test deploy bump

ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))

all: rpm

rpm:
	$(SFOSBUILD) --in-place $(SFOS_VERSION) $(SFOS_ARCH) rpm/cargadgetd.spec

deploy:
	sfosbuild deploy $(DEPLOY_HOST) rpm/cargadgetd.spec

bump:
	@rm -rf "$(ROOT)/rpms/"*
	@python3 -c 'import pathlib,re,sys; p=pathlib.Path(sys.argv[1]); t=p.read_text(); m=re.search("^(Release:\\s*)(\\d+)\\s*$$", t, re.M); m or sys.exit("no Release: line"); old=int(m.group(2)); new=old+1; p.write_text(t[:m.start()]+m.group(1)+str(new)+t[m.end():]); print("Release %d -> %d" % (old, new))' "$(ROOT)/rpm/cargadgetd.spec"

test:
	sfosbuild shell 5.1.0.11 aarch64 rpm/cargadgetd.spec go test ./...

clean:
	@rm -rf ./_out
	@rm -rf ./dist
	@rm -rf ./bin
	@rm -rf ./bin