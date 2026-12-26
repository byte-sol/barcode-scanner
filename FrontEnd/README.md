# Shop frontend

The phone app a shop assistant uses at the counter: sign in, take a customer's
details, scan barcodes into an order, read the bill the shop's billing system
wrote, and (for an admin) manage the shop's logins or (for the superadmin)
browse every table.

React + Vite + TypeScript + Tailwind. No router library, no state library, no
component kit: the screens are plain components with `useState`, `src/router.ts`
is about a hundred lines over the browser's own history, and the API client is
one file of small functions.

Every date and time on screen is the shop's, in Asia/Kolkata, whatever zone the
phone or laptop is set to. `src/dates.ts` is the one place that turns an instant
into a day or a clock time, and the API keeps sending UTC instants.

## Run it

```sh
pnpm install --frozen-lockfile
pnpm dev        # http://localhost:5173
```

In development Vite proxies `/api` to the Go service, `http://127.0.0.1:8080` by
default. Point it elsewhere with `VITE_API_PROXY`, or set `VITE_API_BASE_URL` to
the API's origin when the app is served from somewhere else (Vercel, say).

```sh
pnpm build      # type-check and build
pnpm lint
```

## The screens

| Screen | What it does |
| --- | --- |
| Sign in | Username and password. No email, no company key: the username decides the shop. |
| Orders | The orders of one day, newest first, with a date stepper and a heading over each column. Each row shows the number, customer, the time it was taken, the item count, the total and the bill state. An admin sees the whole shop, a page at a time; a user sees only their own. |
| New order, step 1 | Phone first, then the customer's name, then an optional GST number, which has to look like a GSTIN when it is filled in. Under that the address: three lines of at most 125 characters each, a state field that searches the list as it is typed (Delhi unless another is picked, and a name the list does not have is kept as typed) and a PIN code. Only the name and the phone are required, and each carries a red star; the address is optional. The button says what is missing while it is disabled. |
| New order, step 2 | The scanning screen: camera, the barcode field, the running list, and the three live totals in a sticky bar with the save button. A scan opens a popup for the quantity and the rate; tapping a line's quantity or rate opens that line on the value tapped, with the whole value selected so typing replaces it. A barcode already in the order opens a sheet that shows the line's quantity, rate and total. Going back with lines on the order asks first. |
| Order | One order, with the bill block. While the bill is pending the order can be edited or deleted; once a bill exists the items are closed, but the customer details stay editable. |
| Password | Change your own password. The current one is asked for, the new one twice, and every other device is signed out. |
| Team | Admins only: the shop's logins. Create, deactivate, reset password. |
| Tables | Superadmin only: every table the API exposes, as a hairline list, with add, edit and delete. |

## Designed for a counter, not a desk

Everything here follows from one thing: somebody is standing at a counter with a
customer waiting.

- One column, 390px wide first. There is no sidebar and no menu hiding the main
  action; on a wide screen the column simply stays centred.
- Primary actions sit at the bottom, where a thumb reaches. Buttons are 56px
  tall, the smaller row actions are at least 44px.
- Figures read at a glance are large and use tabular numbers: the order total,
  the customer's name, the barcode, the three totals in the scan bar.
- The scan screen keeps the three totals and the save button fixed at the
  bottom, so nothing has to be scrolled to check or submit an order.
- Numeric fields set `inputMode` so the phone opens the number pad.
- One calm palette, five tokens in `src/index.css`: paper, surface, ink, muted,
  line, plus a green accent and a red used only for destructive actions.
- Every destructive action asks once, in plain words: deleting an order,
  discarding a draft, deleting a table row.

## The bill

Bills are not set from this app. The shop's own billing software writes the bill
number and amount straight into the database, so the UI shows the bill state and
nothing more: `pending` or `generated`, with the number and amount once they are
there. There is no bill form, no bill button, and no call to
`PUT /api/orders/{id}/bill` anywhere in `src`. `api.setBill` is deliberately
absent from the client so nothing can reach for it later.

A generated bill closes the order: the API refuses edits and deletes, and the
detail screen hides both actions.

## A day of orders

The admin list is paged, 100 orders at a time, because a busy shop can pass the
API's 200-row page ceiling before the day is over. The header count is the
API's own `total` for the day, not the number of rows on screen, and the list
ends with a Load more button and a `Showing 100 of 437` line while there is
more to fetch.

A plain user's day comes from `GET /api/orders?date=`, which returns that day's
count, quantity and value with the rows. The admin endpoint sums the same three
over the whole filtered range, not over the page, so both headers say
`12 orders · 84 items · ₹41,200.00` and neither is added up in the browser.

## Type and colour

Six tokens live in the `@theme` block of `src/index.css` and nowhere else:
`paper` (the page), `surface` (rows and inputs), `ink`, `muted`, `line` (every
1px rule), `accent` (the one green) and `danger`. Text sizes are tokens too, so a
row, a label and a figure stay in proportion across screens.

Two faces, both self-hosted and subset to the characters this app prints:
Archivo for headings, numbers and barcodes, IBM Plex Sans for everything else.
Four woff2 files, about 37 KB together, `font-display: swap`, and the two that
the first screen needs are preloaded in `index.html`. No CDN, nothing fetched
from Google.

Numbers that get read at a glance (totals, counts, quantities, barcodes) carry
the `num` utility: Archivo with `tabular-nums`, so digits line up in a column and
a total does not jitter as it grows.

## The camera

The scanning screen uses the browser's own `BarcodeDetector` where it exists
(Chrome on Android), and falls back to `@zxing/browser` where it does not
(Safari, Firefox). The fallback is imported on demand, so a browser that has the
native detector never downloads it.

The camera needs HTTPS in production; `localhost` is exempt. Nothing about it is
load-bearing: if the browser has no camera, the permission is refused, or the
decoder cannot load, the view says so and the barcode field below keeps working.
Typing a barcode by hand is always possible.

Scanning a barcode that is already in the order opens a sheet offering to change
its quantity or cancel, and the same code twice in two seconds counts as one
scan.

The camera that was picked is kept on the device (`pos.camera.v1`), so a phone
with a wide lens and a normal one does not go back to the default lens on the
next order.

## Routes

Every screen has a path, so the phone's back button walks back through the app
instead of closing it, and a link opens the screen it names.

| Path | Screen |
| --- | --- |
| `/` | The day's orders |
| `/orders/new` | Customer details for a new order |
| `/orders/new/items` | The scanning screen for it |
| `/orders/:id` | One order |
| `/orders/:id/items` | Editing that order's items |
| `/orders/:id/customer` | Editing who it is for |
| `/users` | Team, admins only |
| `/password` | Change your own password |
| `/tables` | The console, superadmins only |

`src/router.ts` keeps the browser's history as the stack and the route object
beside it in memory, so going back restores a screen exactly as it was, items
included. A reload has no memory of that: the URL and the saved draft rebuild
what they can, and a half-finished edit of an existing order lands on the order
itself, which is the honest place to be. A screen the signed-in role cannot open
goes back to one it can.

`vercel.json` rewrites every path to `index.html`, so a reload or a shared link
on any of these paths serves the app rather than a 404.

## The draft

An unfinished order is kept in `localStorage` (`pos.draft.v1`): the customer and
the items scanned so far. Starting a new order with a draft present asks whether
to restore it or start fresh. It is cleared on a successful save, on discarding
it, and on sign out. Editing an existing order never touches the draft.

## Money

The API sends money as a decimal string (`"1240.00"`) so nothing is ever added
up in JavaScript. The app formats it for display with `Intl.NumberFormat` in
rupees, and sends rates back as numbers.
