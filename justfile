# List recipes.
default:
	@just --list

# Check required tools, install dependencies, enable git hooks.
setup:
	scripts/setup.sh

# Run the Go server on the fake yt-dlp plus the Vite dev server (YTDLPARR_DEV_REAL=1 for real tools).
dev:
	scripts/dev.sh

# Build the web app and the Go binary into bin/.
build:
	scripts/build.sh

# Regenerate the Go server and web client from api/openapi.yaml.
generate:
	scripts/generate.sh

# Format JSON, YAML, the web app and Go in place.
fmt:
	scripts/fmt.sh

# Run all linters, the generated-code drift check and the private-data check.
lint:
	scripts/lint.sh

# Run the unit and integration layers.
test:
	scripts/test.sh

# Run the unit layer: tooling tests, Go unit tests, web *.test.ts.
test-unit:
	scripts/test-unit.sh

# Run the integration layer: Go integration/ folders, web *.integ.test.tsx.
test-integ:
	scripts/test-integ.sh

# Run the e2e layer: the Go tests in e2e/ and the Playwright journeys.
test-e2e:
	scripts/test-e2e.sh

# Lint, build, then the unit, integration and e2e layers.
check:
	scripts/check.sh

# Build the container image for linux/amd64 and linux/arm64 as yt-dlparr:local (--target debug: a local busybox image).
image *args:
	scripts/image.sh {{args}}

# Run the local image read-only on port 8080, with folders in .cache/run-image/.
run-image *args:
	scripts/run-image.sh {{args}}

# Smoke-test an image read-only: health and probes; --full also downloads (network). Default image yt-dlparr:local.
smoke *args:
	scripts/smoke.sh {{args}}

# Record the yt-dlp fixtures with the pinned yt-dlp (needs the network, ffmpeg and deno).
record-fixtures:
	scripts/record-fixtures.sh

# Mutation-test Go packages with gremlins (slow, manual); --min-efficacy N fails below N%. Reports in .cache/mutate/.
mutate *args:
	scripts/mutate.sh {{args}}
