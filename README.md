# mpd-scrobbler-2

Scrobbler for mpd. Submits listens to Last.fm (and Last.fm-compatible
services) and natively to [ListenBrainz](https://listenbrainz.org).

This is a fork/continuation of
[hawx/mpd-scrobbler](https://github.com/hawx/mpd-scrobbler), which appears
to be unmaintained, with native ListenBrainz support added.

Install with:

``` bash
$ go install github.com/iconoclasthero/mpd-scrobbler-2@latest
```

Then create a config file somewhere, for example
`~/.config/mpd-scrobbler/config.toml`, in the format:

``` toml
[lastfm]
type = "lastfm"
key = "...your lastfm api key..."
secret = "...your lastfm secret..."
username = "...your lastfm username..."
password = "...your lastfm password..."

[trobble]
type = "lastfm"
key = "...your trobble api key..."
secret = "...your trobble secret..."
username = "...your trobble username..."
password = "...your trobble password..."
uri = "...your trobble uri..."

[listenbrainz]
type = "listenbrainz"
token = "...your listenbrainz user token..."
```

Each `[section]` is submitted to independently, so you can scrobble to
several services at once. `type` selects which backend a section uses:

- `type = "lastfm"` (the default, so it can be omitted for backwards
  compatibility) talks to the Last.fm API, or any Last.fm-compatible
  service (like `trobble` above) by overriding `uri`.
- `type = "listenbrainz"` talks to the [ListenBrainz submit-listens
  API](https://listenbrainz.readthedocs.io/en/latest/users/api/core.html).
  You only need a `token`, which you can get from
  https://listenbrainz.org/settings/. Set `uri` if you're pointing at a
  self-hosted or otherwise compatible server; it defaults to the official
  `https://api.listenbrainz.org/1/submit-listens`.

Note ListenBrainz's listen format has no dedicated album-artist field, so
that piece of metadata isn't submitted for `listenbrainz` sections.

It can then be run with:

``` bash
$ mpd-scrobbler-2 --config ~/.config/mpd-scrobbler/config.toml
...
```

## Attribution

This project is a derivative of
[hawx/mpd-scrobbler](https://github.com/hawx/mpd-scrobbler) by Joshua
Hawxwell, licensed under the MIT license (see `LICENSE`). The vendored
Last.fm client in `scrobble/lastfm` is separately MIT-licensed by Kohei
Shitaune (see `scrobble/lastfm/LICENSE`) and is unmodified.
