BINARY_NAME = sdrainer
VERSION_NUMBER ?= $(shell git describe --tags | sed -E 's#v##')
GITCOMMIT = $(shell git rev-parse --verify --short HEAD)
BUILDTIME = $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

ARCH = x86_64
DESTDIR ?=

.PHONY: all
all: clean test build

.PHONY: clean
clean:
	go clean
	rm -f ${BINARY_NAME}

.PHONY: generate
generate:
	go generate ./scope/pb

.PHONY: test
test:
	go test -v -timeout=90s -count 1 ./...

.PHONY: test-extended
test-extended:
	go test -v -race -timeout=1000s -count 2 ./...

.PHONY: build
build:
	go build -trimpath -buildmode=pie -mod=readonly -modcacherw -v -ldflags "-linkmode internal -extldflags \"${LDFLAGS}\" -X github.com/ftl/sdrainer/cmd.version=${VERSION_NUMBER} -X github.com/ftl/sdrainer/cmd.gitCommit=${GITCOMMIT} -X github.com/ftl/sdrainer/cmd.buildTime=${BUILDTIME}" -o ${BINARY_NAME} .

.PHONY: run
run: build
	go run .

# The synthetic I/Q bands of vail-decoder, see doc/architecture.md, section 8.5. It needs git,
# python3 and numpy.
VAIL_DIR ?= /tmp/vail-decoder
VAIL_COMMIT ?= d0c7d8dd49e8af67e3ce48df09831d909cd5aaab
VAIL_SUITE = ${VAIL_DIR}/suite
VAIL_RATE = 96000

${VAIL_DIR}/tools/iqgen.py:
	git clone https://github.com/TheRealKamisama/vail-decoder ${VAIL_DIR}
	git -C ${VAIL_DIR} checkout ${VAIL_COMMIT}

${VAIL_SUITE}/band_14040000Hz.truth.json: ${VAIL_DIR}/tools/iqgen.py
	python3 -I ${VAIL_DIR}/tools/iqgen.py --suite ${VAIL_SUITE} --rate ${VAIL_RATE} --float

.PHONY: benchmark-vail
benchmark-vail: build ${VAIL_SUITE}/band_14040000Hz.truth.json
	python3 -I ${VAIL_DIR}/tools/iqscore.py --suite ${VAIL_SUITE} --jobs 3 \
		--report ${VAIL_DIR}/report.json --save-lines ${VAIL_DIR}/lines \
		--run 'f={wav}; c=$${f##*_}; ${CURDIR}/${BINARY_NAME} replay --iq-filename "$$f" --iq-sample-rate ${VAIL_RATE} --center $${c%Hz.wav} --json --marks'
	go run ./tools/spotscore ${VAIL_SUITE} ${VAIL_DIR}/lines
	go run ./tools/markscore ${VAIL_SUITE} ${VAIL_DIR}/lines
