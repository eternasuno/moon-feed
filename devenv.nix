{pkgs, ...}: {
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

  scripts.check.exec = ''
    set -e
    go tool -modfile="$DEVENV_ROOT/golangci-lint.mod" golangci-lint run ./...
    pnpm --dir "$DEVENV_ROOT/web" exec biome check
  '';
  scripts.tests.exec = "exec go test -race -timeout=30s ./...";
  scripts.lua-test.exec = "exec go test -race -timeout=30s -count=1 -v ./internal/luaprobe";

  enterTest = "tests";
}
