# List recipes.
default:
	@just --list

# Check required tools, install dependencies, enable git hooks.
setup:
	scripts/setup.sh

# Run the Vite dev server (the Go server arrives in Phase 1).
dev:
	scripts/dev.sh

# Build the web app and the Go binary into bin/.
build:
	scripts/build.sh

# Run all linters and the private-data check.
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

# Record yt-dlp fixtures.
record-fixtures:
	scripts/not-yet.sh record-fixtures 1
