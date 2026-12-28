# REST API

The base address is wherever the app is served, such as
`http://<server>:8100/api/v1` or `https://<pod>.<tailnet>.ts.net/api/v1`.
Bodies are JSON in both directions, and `POST` and `PATCH` need
`Content-Type: application/json`. There is no login.

## Items

```json
{
  "id": "K5QO3V0W2BTHXC7GZ4PM1NRD6J",
  "name": "Milk",
  "quantity": "2 cartons",
  "section": "dairy",
  "checked": false,
  "created_at": "2026-12-28T18:04:33.512Z",
  "updated_at": "2026-12-28T18:04:33.512Z"
}
```

`quantity` is free text and may be empty. `checked` means it is in the basket.

| Request | Answer |
|---|---|
| `GET /items` | `{"revision": 12, "items": [...]}` in the order of the shop's sections |
| `GET /items?checked=false` | Only what is still to buy (`true`: only what is in the basket) |
| `GET /items?name=milk` | Only items that match the name, see below |
| `POST /items` | `{"result": "added", "item": {...}}` |
| `GET /items/{id}` | `{"item": {...}}` |
| `PATCH /items/{id}` | `{"item": {...}}` |
| `DELETE /items/{id}` | 204, no body |
| `DELETE /items?checked=true` | `{"removed": 3}`, after clearing what is in the basket |
| `DELETE /items?all=true` | `{"removed": 9}`, after emptying the list |

### Adding

Only `name` is required. `quantity`, `section`, `checked` and `id` are optional.
Without a section, the server uses the one last chosen for that item, or guesses.

Nothing is listed twice. Names are the same if they differ only in case, plural,
punctuation or a leading "some", "a", "an" or "the". `result` says what happened:

- `added` (status 201): it is new on the list.
- `exists` (200): it was already on the list.
- `restored` (200): it had been checked off, and is back on the list.

In all cases a `quantity` or `section` that was sent replaces the old one. It is
safe to send a request again when no answer came. A client that works offline can
choose the `id` itself, so that it can refer to the item before it is sent. The
answer may carry a different `id` if the item was already there.

### Finding by name

`?name=` returns items with the same name, by the rules above. If there are none,
it returns items whose name contains all the words: `milk` finds "Oat milk". It
may return several, so ask which one was meant.

### Changing

Send any of `name`, `quantity`, `section` and `checked`. Renaming an item to one
that is already listed is refused with 409.

## Other requests

- `GET /sections`: `{"sections": [{"id": "produce", "name": "Fruit and vegetables"}, ...]}`
- `GET /suggestions?q=mi&limit=10`: `{"suggestions": [{"name": "Milk", "section": "dairy"}]}`,
  things listed before, most used first. Without `q`, all of them. `limit` goes up to 500.
- `GET /about`: `{"name": "Shopping list", "version": "0.1.0"}`
- `GET /events`: a stream of [server-sent events][sse]. A `change` event with
  `{"revision": 13}` comes on connecting and after each change. Fetch the list again
  when it does. Several quick changes may arrive as one event.

`/healthz`, outside `/api/v1`, answers `ok`.

[sse]: https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events

## Errors

`{"error": "name is required"}`, in words fit to show.

| Status | Meaning |
|---|---|
| 400 | The request makes no sense, or has an unknown field |
| 403 | A page on another website tried to change the list |
| 404 | No such item or address |
| 409 | Another item already has that name |
| 413 | The body is over 16 kB |

## Example

```sh
api=http://localhost:8100/api/v1
curl $api/items --json '{"name": "Milk", "quantity": "2 cartons"}'

# "Check off the milk"
id=$(curl -s "$api/items?name=milk&checked=false" | jq -r '.items[0].id')
curl -X PATCH $api/items/$id --json '{"checked": true}'
```
