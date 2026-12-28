{
  description = "drivetek-connect-cli - the Drivetek Connect CLI";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  outputs = {nixpkgs, ...}: let
    supportedSystems = [
      "x86_64-linux"
      "aarch64-linux"
      "x86_64-darwin"
      "aarch64-darwin"
    ];
    forAllSystems = nixpkgs.lib.genAttrs supportedSystems;
    pkgsFor = system: nixpkgs.legacyPackages.${system};
  in {
    packages = forAllSystems (
      system: let
        pkgs = pkgsFor system;
      in rec {
        drivetek-connect-cli = pkgs.buildGoModule (finalAttrs: {
          pname = "drivetek-connect-cli";
          # The upstream release this branch is rebased on; the Drivetek
          # version (version.Number) stays "dev" in a Nix build.
          version = pkgs.lib.removeSuffix "\n" (builtins.readFile ./UPSTREAM_VERSION);
          src = ./.;

          vendorHash = "sha256-00YSmH18Mjm7e17cbTAPwWhCyFXldO5BKJRVYL5VzbM=";

          # A module of its own (go.mod points there), not a package to build.
          excludedPackages = ["third_party"];

          ldflags = [
            "-s"
            "-w"
            "-X github.com/t1nk333r/drivetek-connect-cli/internal/version.Upstream=${finalAttrs.version}"
          ];

          # go install names the binary after the module; the command is
          # drivetek-connect.
          postInstall = ''
            mv $out/bin/drivetek-connect-cli $out/bin/drivetek-connect
          '';

          meta = with pkgs.lib; {
            description = "Drivetek Connect CLI";
            homepage = "https://github.com/drivetek-sa/drivetek-connect-cli";
            license = licenses.unfree;
            maintainers = [];
            mainProgram = "drivetek-connect";
          };
        });

        default = drivetek-connect-cli;
      }
    );

    devShells = forAllSystems (
      system: let
        pkgs = pkgsFor system;

        inherit
          (pkgs)
          go
          golangci-lint
          ;
      in {
        default = pkgs.mkShell {
          buildInputs = [
            go
            golangci-lint
          ];
        };
      }
    );
  };
}
