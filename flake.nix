{
  description = "onWatch - Go CLI for AI quota tracking";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs { inherit system; };
        lib = pkgs.lib;
        version = lib.removeSuffix "\n" (builtins.readFile ./VERSION);
        # The locked package set ships 1.26.4. Keep Go's local toolchain
        # policy and build the patch release required by go.mod.
        goToolchain = if lib.versionAtLeast pkgs.go.version "1.26.11" then pkgs.go
          else pkgs.go_1_26.overrideAttrs (_: {
            version = "1.26.11";
            src = pkgs.fetchurl {
              url = "https://go.dev/dl/go1.26.11.src.tar.gz";
              hash = "sha256-1EEBsP8n7SpMda1GwXucdDWSCeLrLKfJ32y0/baOGWk=";
            };
          });
        buildGo = pkgs.buildGoModule.override { go = goToolchain; };
        onwatchArgs = {
          pname = "onwatch";
          inherit version;
          src = ./.;
          subPackages = [ "cmd/onwatch" ];
          nativeCheckInputs = [ pkgs.gitMinimal pkgs.python3 ] ++ lib.optionals pkgs.stdenv.isLinux [ pkgs.procps ];
          vendorHash = "sha256-np9gEEtCtNqLZWQdIOnSBKlpVom1MazHHy/a5DZJPWs=";
          ldflags = [
            "-s"
            "-w"
            "-X main.version=${version}"
          ];
          # The Linux tray companion is pure Go (D-Bus StatusNotifierItem), so
          # it compiles into the static binary. macOS needs cgo for its menubar
          # and is left out of the Nix build.
          tags = lib.optionals pkgs.stdenv.isLinux [ "menubar" ];
          env.CGO_ENABLED = 0;
        };
        # Nix sandboxes can have parent directories owned by an unmapped
        # uid. Keep path ownership checks intact. Build these tests with the
        # same Nix toolchain and run them on the host in the Nix CI job.
        relayHostTests = [
          "TestRelayLocalCheckpointCLI"
          "TestRelayCLIRefusesUnprivateStateAndSidecars"
          "TestRelayCLIExportsExactReimportableEnvelope"
          "TestRelayCLIEnforcesStoredModeBeforeOpeningAnyBroker"
        ];
        onwatch = buildGo (onwatchArgs // {
          checkFlags = [ "-skip=^(${lib.concatStringsSep "|" relayHostTests})$" ];
        });
      in
      {
        packages = {
          inherit onwatch;
          relay-tests = buildGo (onwatchArgs // { buildTestBinaries = true; });
          default = onwatch;
        };

        apps.default = {
          type = "app";
          program = "${onwatch}/bin/onwatch";
        };

        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            goToolchain
            gopls
            gotools
            gofumpt
          ];
        };
      });
}
