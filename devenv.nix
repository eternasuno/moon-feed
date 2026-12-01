{pkgs, ...}: {
  languages = {
    go = {
      enable = true;
      package = pkgs.go_1_26;
    };
    javascript = {
      enable = true;
      pnpm.enable = true;
    };
  };

  # .env is managed by SecretSpec's dotenv provider, not devenv's dotenv
  # integration, so silence the "found .env but not enabled" hint.
  dotenv.disableHint = true;

  scripts.check.exec = "exec go vet ./...";
  scripts.tests.exec = "exec go test -race -timeout=30s ./...";
  scripts.lua-test.exec = "exec go test -race -timeout=30s -count=1 -v ./internal/luaprobe";

  enterTest = "tests";
}
