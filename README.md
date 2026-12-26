# swenv

Tired of manually rewriting your `.env` file just to change the environment? This little CLI app does the job for you!

Prepare a couple of `.env.<environment>` files like `.env.dev` or `.env.prod` and switch quickly between them with `swenv <environment>`.

The selected environment will be copied into the `.env` file.

## Install

### Homebrew (macOS and Linux)

```bash
brew install BasileosFelices/tap/swenv
```

To upgrade:
```bash
brew upgrade swenv
```

### Scoop (Windows)

```powershell
scoop bucket add BasileosFelices https://github.com/BasileosFelices/scoop-bucket
scoop install swenv
```

To upgrade:
```powershell
scoop update swenv
```

### Go install

```bash
go install github.com/BasileosFelices/swenv@latest
```

### GitHub Releases

Download the appropriate binary from the [Releases page](https://github.com/BasileosFelices/swenv/releases) for your platform.

## Usage

You can always run `swenv --help` for all available commands:

- `swenv list` / `swenv ls` (or just `swenv`) — Lists available environment files, example files, and shows which environment is currently active (or `modified` if `.env` has unsaved edits).
- `swenv switch <env>` / `swenv sw <env>` (or just `swenv <env>`) — Switches `.env` to `.env.<env>`.
  - Protects unsaved local edits in `.env`: interactively prompts to `[s]ave as .env.<name>`, `[d]iscard`, or `[c]ancel`. In non-interactive shells, exits safely unless `--force` / `-f` is passed.
- `swenv save <env>` — Saves the current `.env` file back to `.env.<env>` (backing up the previous `.env.<env>` if it already exists).

Before overwriting `.env` on switch (or an existing `.env.<env>` on save), the previous file is backed up to `.env.swenv.lastenvbackup`.

## Troubleshooting

### macOS: "swenv cannot be opened because the developer cannot be verified"

This happens because the binary isn't code-signed. To fix:

1. Open **System Settings → Privacy & Security**
2. Scroll down and click **"Open Anyway"** next to the swenv warning

Or run:
```bash
xattr -d com.apple.quarantine $(which swenv)
```

## Recommended `.gitignore`

I recommend adding the following into your project `.gitignore` file. It prevents all environment files from being committed while allowing the examples.
```gitignore
# env files
.env*
!.env*.example
```
