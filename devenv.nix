{
  pkgs,
  lib,
  ...
}: {
  languages = {
    go = {
      enable = true;
    };
    javascript = {
      enable = true;
      pnpm.enable = true;
    };
  };

  # Let go download the version required by go.mod when nixpkgs is behind;
  # devenv defaults to "local".
  env.GOTOOLCHAIN = lib.mkForce "auto";

  # .env is managed by SecretSpec's dotenv provider, not devenv's dotenv
  # integration, so silence the "found .env but not enabled" hint.
  dotenv.disableHint = true;

  # `devenv up` starts the backend (:8080) and Vite HMR (:5173).
  # Open http://localhost:5173; dev variables live in secretspec.toml and .env.
  # The `dev` build tag skips embedding web/dist, which Vite makes unnecessary.
  processes.backend.exec = "exec secretspec run --provider dotenv -- go run -tags dev ./cmd/moonfeed";
  processes.frontend.exec = "exec pnpm --dir web dev";

  # Run from the repository root. `test` is avoided because the shell builtin
  # would shadow the script in PATH.
  scripts.build.exec = "pnpm --dir web build && go build ./cmd/moonfeed";
  scripts.check.exec = "go tool golangci-lint run ./... && pnpm --dir web check";
  scripts.tests.exec = "go test -race -timeout=30s ./... && pnpm --dir web test";

  profiles.e2e.module = {
    env = {
      PLAYWRIGHT_BROWSERS_PATH = "${pkgs.playwright-driver.passthru.selectBrowsers {
        withChromium = false;
        withChromiumHeadlessShell = true;
        withFirefox = false;
        withWebkit = false;
        withFfmpeg = false;
      }}";
      PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD = "1";
      PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS = "true";
    };

    scripts.e2e.exec = ''
      set -euo pipefail
      work=$(mktemp -d)
      trap 'rm -rf "$work"' EXIT
      bin=''${E2E_MOONFEED_BIN:-}
      if [ -z "$bin" ]; then
        pnpm --dir "$DEVENV_ROOT/web" build
        go build -C "$DEVENV_ROOT" -o "$work/moonfeed" ./cmd/moonfeed
        bin="$work/moonfeed"
      fi

      go test -C "$DEVENV_ROOT" -tags workerprocess -count=1 ./internal/worker/
      bin=$(realpath "$bin")
      E2E_MOONFEED_BIN="$bin" E2E_DATA_DIR="$work/data" \
        pnpm --dir "$DEVENV_ROOT/web" exec playwright test "$@"
    '';
  };

  # Release artifacts for the Dockerfile: the SPA, static linux/amd64 and
  # linux/arm64 binaries, and the empty /data directory, all under out/.
  scripts.release-build.exec = ''
    set -euo pipefail
    out="$DEVENV_ROOT/out"
    rm -rf "$out"
    pnpm --dir "$DEVENV_ROOT/web" build
    for arch in amd64 arm64; do
      CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -C "$DEVENV_ROOT" \
        -trimpath -ldflags="-s -w" -o "$out/linux/$arch/moonfeed" ./cmd/moonfeed
    done
    mkdir -m 0700 "$out/empty-data"
  '';
}
