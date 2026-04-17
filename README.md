# romranch

A CLI tool that parses Nintendo Switch NSP files, matches them against a
[TitleDB](https://github.com/blawar/titledb), and renames them to a
standardized format:

```
Game Name [TitleID][vVersion].nsp
Game Name [TitleID][vVersion][YYYY-MM-DD].nsp   (when release date is known)
```

Optionally compresses to NSZ via [nsz](https://github.com/nicoboss/nsz).

## Usage

First, fetch the title databases:

```sh
romranch --update
```

This downloads `US.en.json` and `versions.json` from the TitleDB repository
into `~/.config/romranch/`.

Then rename your NSP files:

```sh
romranch game.nsp
romranch *.nsp
romranch --dry-run game.nsp        # preview without renaming
romranch --compress game.nsp       # rename and compress to .nsz
```

### Flags

| Flag | Description |
|------|-------------|
| `-u, --update` | Fetch latest TitleDB and versions from GitHub |
| `-c, --compress` | Compress to NSZ (requires `nsz` installed) |
| `-n, --dry-run` | Show what would happen without making changes |
| `-t, --titledb` | Path to TitleDB JSON file |
| `-v, --versions` | Path to versions JSON file |

### Database resolution

When `-t` or `-v` are not specified, romranch looks for the database files in:

1. `~/.config/romranch/` (populated by `--update`)
2. The current working directory

## Installation

### NixOS with flakes

Add romranch as a flake input:

```nix
# flake.nix
{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    romranch.url = "github:soup6020/romranch";
  };

  # ...
}
```

Then reference it in your NixOS configuration:

```nix
# configuration.nix
{ pkgs, inputs, ... }:

{
  environment.systemPackages = [
    inputs.romranch.packages.${pkgs.stdenv.hostPlatform.system}.default
  ];
}
```

### Try without installing

```sh
nix run github:soup6020/romranch -- --help
```

## Building

### With Nix

```sh
nix build
./result/bin/romranch --help
```

### With Go

```sh
go build -o romranch .
```

### Development shell

```sh
nix develop
```

## License

This project is licensed under the [GNU General Public License v3.0](LICENSE).

The TitleDB data (fetched via `--update`) is provided by
[blawar/titledb](https://github.com/blawar/titledb) under the MIT license.
