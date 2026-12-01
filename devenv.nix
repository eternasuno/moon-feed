{config, lib, pkgs, ...}: {
  languages = {
    go = {
      enable = true;
      package = pkgs.go_1_27;
    };
    javascript = {
      enable = true;
      directory = "./web";
      pnpm = {
        enable = true;
        install.enable = true;
      };
    };
  };

  # .env is managed by SecretSpec's dotenv provider, not devenv's dotenv
  # integration, so silence the "found .env but not enabled" hint.
  dotenv.disableHint = true;

  scripts.build.exec = ''
    cd "$DEVENV_ROOT" && pnpm --dir web build && touch web/dist/.gitkeep && exec go build ./cmd/moonfeed
  '';

  processes = lib.mkIf (!config.devenv.isTesting) {
    vite.exec = ''
      cd "$DEVENV_ROOT" && exec pnpm --dir web dev
    '';
    moonfeed = {
      exec = ''
        set -e
        cd "$DEVENV_ROOT"
        mkdir -p web/dist "$DEVENV_STATE"
        touch web/dist/.gitkeep
        go build -o "$DEVENV_STATE/moonfeed" ./cmd/moonfeed
        exec secretspec run --provider "''${SECRETSPEC_PROVIDER:-dotenv}" -- "$DEVENV_STATE/moonfeed"
      '';
      shutdown.grace = 15;
    };
  };

  scripts.check.exec = ''
    set -e
    go tool -modfile="$DEVENV_ROOT/golangci-lint.mod" golangci-lint run ./...
    pnpm --dir "$DEVENV_ROOT/web" exec biome check
  '';
  scripts.tests.exec = "exec go test -race -timeout=30s ./...";
  scripts.lua-test.exec = "exec go test -race -timeout=30s -count=1 -v ./internal/luaprobe";

  enterTest = "tests";
}
