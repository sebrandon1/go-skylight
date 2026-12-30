# Getting started

## 1. Install

```bash
go install github.com/sebrandon1/go-skylight@latest
```

## 2. Log in and save your credentials

```console
$ skylight login
Email: you@example.com
Password:
Logging in as you@example.com...
Login successful!
Found 1 frame: "Kitchen Frame" (3136444)
...
Credentials saved to ~/.skylight/config
```

The password isn't echoed. This saves your credentials, and your frame if the account has only one, to `~/.skylight/config` so you don't need to pass flags on every command. With several frames, `login` lists them and asks which one to use.

In a script, pass the password on stdin, never as a flag (it would end up in shell history and `ps`):

```bash
printf '%s' "$SKYLIGHT_PASSWORD" | skylight login --email you@example.com --password-stdin --save
```

## 3. Find your frame ID

If login saved your frame, skip this step. Otherwise list your frames:

```bash
skylight frame list
```

```json
[
  { "id": "3136444", "name": "Kitchen Frame", "timezone": "America/Chicago" }
]
```

Save it to your config so you never have to type it again:

```bash
skylight config set SKYLIGHT_FRAME_ID 3136444
```

From here, every command automatically uses this frame.
