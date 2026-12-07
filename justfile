[doc('List recipes')]
default:
	@just --list

[doc('Check required tools, install dependencies, enable git hooks')]
setup:
	scripts/setup.sh

[doc('Run the Go server on the fake yt-dlp plus the Vite dev server (YTDLPARR_DEV_REAL=1 for real tools)')]
dev:
	scripts/dev.sh

[doc('Build the web app and the Go binary into bin/')]
build:
	scripts/build.sh

[doc('Regenerate the Go server and web client from api/openapi.yaml')]
generate:
	scripts/generate.sh

[doc('Format JSON, YAML, the web app and Go in place')]
fmt:
	scripts/fmt.sh

[doc('Run all linters, the generated-code drift check and the private-data check')]
lint:
	scripts/lint.sh

[doc('Run the unit and integration layers')]
test:
	scripts/test.sh

[doc('Run the unit layer: tooling tests, Go unit tests, web *.test.ts')]
test-unit:
	scripts/test-unit.sh

[doc('Run the integration layer: Go integration/ folders, web *.integ.test.tsx')]
test-integ:
	scripts/test-integ.sh

[doc('Run the e2e layer: the Go tests in e2e/ and the Playwright journeys')]
test-e2e:
	scripts/test-e2e.sh

[doc('Lint, build, then the unit, integration and e2e layers')]
check:
	scripts/check.sh

[doc('Build the container image for linux/amd64 and linux/arm64 as yt-dlparr:local (--target debug: a local busybox image)')]
image *args:
	scripts/image.sh {{args}}

[doc('Run the local image read-only on port 8080, with folders in .cache/run-image/')]
run-image *args:
	scripts/run-image.sh {{args}}

[doc('Smoke-test an image read-only: health and probes; --full also downloads (network). Default image yt-dlparr:local')]
smoke *args:
	scripts/smoke.sh {{args}}

[doc('Record the yt-dlp fixtures with the pinned yt-dlp (needs the network, ffmpeg and deno)')]
record-fixtures:
	scripts/record-fixtures.sh

[doc('Mutation-test Go packages with gremlins (slow, manual); --min-efficacy N fails below N%. Reports in .cache/mutate/')]
mutate *args:
	scripts/mutate.sh {{args}}
