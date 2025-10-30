BINARY=acmeDNS
LDFLAGS=-ldflags "-s -w"
BUILDFLAGS=-trimpath

build:
	go build -tags=${MODULES} -o bin/${BINARY} .

release:
	CGO_ENABLED=0 GOOS=linux go build ${BUILDFLAGS} ${LDFLAGS} -o bin/${BINARY}.bin .

clean:
	if [ -d "bin/" ]; then find bin/ -type f -delete ;fi
	if [ -d "bin/" ]; then rm -d bin/ ;fi
