# hugo-carve

[![CI](https://img.shields.io/github/actions/workflow/status/markup-carve/hugo-carve/ci.yml?branch=main&label=CI)](https://github.com/markup-carve/hugo-carve/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/markup-carve/hugo-carve.svg)](https://pkg.go.dev/github.com/markup-carve/hugo-carve)
[![Release](https://img.shields.io/github/v/release/markup-carve/hugo-carve)](https://github.com/markup-carve/hugo-carve/releases/latest)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Hugo preprocessor for Carve pages, using the Carve 0.2 engine from carve-go 0.2. It converts `.crv` content before Hugo builds the site. Read the [Carve documentation](https://markup-carve.github.io/carve/) for the language syntax.

## Install

```sh
go install github.com/markup-carve/hugo-carve/cmd/hugo-carve@latest
```

## Usage

Add this to your site's `hugo.toml`, above any `[table]`. Hugo refuses HTML content pages without `allowContent`, which has to list every content format the site uses, and `ignoreFiles` keeps the raw `.crv` sources out of `public/`:

```toml
ignoreFiles = ['(?i)\.crv$']

[security]
allowContent = ['^text/html$', '^text/markdown$']
```

Then convert and build:

```sh
hugo-carve --content content
hugo
```

## Documentation

- [Carve documentation](https://markup-carve.github.io/carve/)
- [Documentation index](docs/README.md)
- [Reference](docs/reference.md)
- [Development](docs/development.md)
