# Home Shopping List

The household's shopping list, on your own server. Use it on a phone in the shop,
from any browser, or through its [REST API](docs/api.md), which the kitchen screen's
voice control uses.

- Items are grouped by section of the shop, in the order you walk it. The section
  is guessed from the name; change it once and it is remembered.
- Type `2 lemons` or `500 g flour` to add a quantity. Things bought before are
  suggested as you type.
- Every open screen shows changes at once.
- It works without signal. Changes made in the shop are kept on the phone and sent
  when it can reach the server again, as long as the app is open.

## Install

```sh
sudo snap install home-shopping-list --edge
```

Open `http://<this machine>:8100`.

### On your tailnet, with pokapod

```sh
pokapod deploy home-shopping-list --channel latest/edge --port 8100
```

Links in the app are relative, so it needs no `--set-base-url`.

There is no login. Anyone who can reach the port can change the list, so do not
expose it to the internet.

### As an app on your phone

Installing it, and opening it without signal, need HTTPS, so use the tailnet address
that pokapod gives you. The page offers to install itself, or:

- **Android, Chrome**: menu, then *Add to Home screen*, then *Install*.
- **iPhone and iPad, Safari**: Share, then *Add to Home Screen*.

## Settings

Set these with `sudo snap set home-shopping-list name=value`.

| Name | Default | Meaning |
|---|---|---|
| `port` | `8100` | Port to serve on |
| `listen` | all addresses | One address to serve on, such as `127.0.0.1` |
| `list-name` | `Shopping list` | Title of the page and name of the installed app |

The list lives in `/var/snap/home-shopping-list/common/list.db`.

## Develop

```sh
go test ./...
go run ./cmd/home-shopping-list serve     # keeps its database in ./data
```

Every setting has a matching variable, such as `HSL_PORT`. Build the snap with
`snapcraft pack`.

Pushes to `main` publish to the `edge` channel once the snap name is registered
and the `SNAPCRAFT_STORE_CREDENTIALS` secret is set.

The Barlow typeface in `web/` is under the SIL Open Font License.
