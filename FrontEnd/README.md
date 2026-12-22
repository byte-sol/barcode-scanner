# Shop frontend

The phone app a shop assistant uses at the counter: sign in, take a customer's
details, scan barcodes into an order, set the bill number, and (for an admin)
manage the shop's logins or (for the superadmin) browse every table.

React + Vite + TypeScript + Tailwind. No router, no state library, no component
kit: the screens are plain components with `useState`, and the API client is one
file of small functions.

## Run it

```sh
npm install
npm run dev        # http://localhost:5173
```

In development Vite proxies `/api` to the Go service, `http://127.0.0.1:8080` by
default. Point it elsewhere with `VITE_API_PROXY`, or set `VITE_API_BASE_URL` to
the API's origin when the app is served from somewhere else (Vercel, say).

```sh
npm run build      # type-check and build
npm run lint
```

## The screens

| Screen | What it does |
| --- | --- |
| Sign in | Username and password. No email, no company key: the username decides the shop. |
| Orders | The orders of one day, newest first, with a date stepper. Each row shows the number, customer, item count, total and bill state; the Set bill action opens the bill sheet. |
| New order, step 1 | Customer name, phone, address. All three required. |
| New order, step 2 | The scanning screen: camera, barcode/quantity/rate, the running list, and the three live totals in a sticky bar with the save button. |
| Order | One order, read only, with the bill block. While the bill is pending the order can be edited or deleted; once billed only the bill number and amount can change. |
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

## The draft

An unfinished order is kept in `localStorage` (`pos.draft.v1`): the customer and
the items scanned so far. Starting a new order with a draft present asks whether
to restore it or start fresh. It is cleared on a successful save, on discarding
it, and on sign out. Editing an existing order never touches the draft.

## Money

The API sends money as a decimal string (`"1240.00"`) so nothing is ever added
up in JavaScript. The app formats it for display with `Intl.NumberFormat` in
rupees, and sends rates back as numbers.
