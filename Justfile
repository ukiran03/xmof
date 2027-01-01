set shell := ["bash", "-euo", "pipefail", "-c"]

bin_dir := "./bin"
install_dir := "/usr/local/bin"

# List available recipes
default:
    @just --list

# Build xmofd and xmof binaries into ./bin
build:
    mkdir -p {{bin_dir}}
    go build -o {{bin_dir}}/xmofd ./cmd/xmofd
    go build -o {{bin_dir}}/xmof ./cmd/xmof

# Copy built binaries to /usr/local/bin
copy: build
    cp {{bin_dir}}/xmofd {{install_dir}}/
    cp {{bin_dir}}/xmof {{install_dir}}/

# Run Go tests
test:
    go test ./...

# Format Go source files
fmt:
    gofmt -w .

# Run go vet checks
vet:
    go vet ./...

# Tidy go.mod and go.sum
tidy:
    go mod tidy

# Remove build artifacts
clean:
    rm -rf {{bin_dir}}
