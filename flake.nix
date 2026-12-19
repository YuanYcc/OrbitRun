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
        onwatch = buildGo {
          pname = "onwatch";
          inherit version;
          src = ./.;
          subPackages = [ "cmd/onwatch" ];
          nativeCheckInputs = [ pkgs.gitMinimal pkgs.python3 ] ++ lib.optionals pkgs.stdenv.isLinux [ pkgs.procps ];
          # Nix can use a group-writable /build. Local relay tests require
          # trusted parents of the private state directory, including TMPDIR.
          preCheck = ''
            tmpCheck=$(mktemp -d /tmp/orbitrun-check.XXXXXXXX)
            export TMPDIR=$(cd "$tmpCheck" && pwd -P)
          '';
          postCheck = ''
            rm -rf -- "$tmpCheck"
          '';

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
      in
      {
        packages = {
          inherit onwatch;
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
