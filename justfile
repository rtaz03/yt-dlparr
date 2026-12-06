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

# Run Go and web tests.
test:
	scripts/test.sh

# Lint, test and build.
check:
	scripts/check.sh

# Build the container image.
image:
	scripts/not-yet.sh image 3

# Run the container image.
run-image:
	scripts/not-yet.sh run-image 3

# Smoke-test the container image.
smoke:
	scripts/not-yet.sh smoke 3

# Record the yt-dlp fixtures with the pinned yt-dlp (needs the network, ffmpeg and deno).
record-fixtures:
	scripts/record-fixtures.sh
