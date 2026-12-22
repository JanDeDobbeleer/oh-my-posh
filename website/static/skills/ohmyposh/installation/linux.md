# Oh My Posh — Linux Installation

> **Prerequisites:** `curl`, `unzip`, `realpath`, and `dirname` must be available.
> Make sure `curl` and the client certificate store are up to date.

## Install

```bash
curl -s https://ohmyposh.dev/install.sh | bash -s
```

By default, the script reuses the existing binary's resolved directory; otherwise it selects writable
`~/bin`, or creates/uses `~/.local/bin`. To install to a custom location:

```bash
curl -s https://ohmyposh.dev/install.sh | bash -s -- -d ~/bin
```

## Update

Re-run the install script — it replaces the existing binary in-place.

## After installing

If the installation directory is not on `$PATH`, add it before restarting the terminal, then proceed to the
[shell setup guide](/skills/ohmyposh/SKILL.md).
